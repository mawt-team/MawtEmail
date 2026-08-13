package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

// CardDAV 协议暴露(RFC 6352 最小可用子集):
// HTTP Basic 认证(邮箱+密码),单地址簿模型 /carddav/{email}/addressbook/。
// 支持 OPTIONS / PROPFIND(Depth 0/1) / REPORT addressbook-multiget / GET / PUT / DELETE。

const carddavProdNote = "MawtEmail CardDAV"

// handleWellKnownCardDAV 重定向服务发现路径到地址簿主路径。
func (s *Server) handleWellKnownCardDAV(w http.ResponseWriter, r *http.Request) {
	u, dom, ok := s.caldavUser(r)
	if !ok {
		caldavUnauthorized(w)
		return
	}
	http.Redirect(w, r, "/carddav/"+u.LocalPart+"@"+dom+"/addressbook/", http.StatusMovedPermanently)
}

// handleCardDAV 分发 CardDAV 请求(按路径段:principal / 地址簿集合 / 名片资源)。
func (s *Server) handleCardDAV(w http.ResponseWriter, r *http.Request) {
	u, dom, ok := s.caldavUser(r)
	if !ok {
		caldavUnauthorized(w)
		return
	}
	email := u.LocalPart + "@" + dom
	base := "/carddav/" + email
	abHome := base + "/addressbook/"

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == "/carddav" || path == base:
		if r.Method == http.MethodOptions {
			carddavOptions(w)
			return
		}
		if r.Method != "PROPFIND" {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		s.carddavPropfindPrincipal(w, r, email, abHome)
	case path == base+"/addressbook":
		switch r.Method {
		case http.MethodOptions:
			carddavOptions(w)
		case "PROPFIND":
			s.carddavPropfindBook(w, r, u, abHome)
		case "REPORT":
			s.handleCardDAVReport(w, r, u)
		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	default:
		rest, found := strings.CutPrefix(path, base+"/addressbook/")
		if !found || !strings.HasSuffix(rest, ".vcf") {
			http.NotFound(w, r)
			return
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(rest, ".vcf"), 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		s.carddavCard(w, r, u, id, abHome+rest)
	}
}

func carddavOptions(w http.ResponseWriter) {
	w.Header().Set("DAV", "1, addressbook")
	w.Header().Set("Allow", "OPTIONS, GET, PUT, DELETE, PROPFIND, REPORT")
	w.WriteHeader(http.StatusNoContent)
}

// carddavCard 处理单个名片资源的 OPTIONS/PROPFIND/GET/PUT/DELETE。
func (s *Server) carddavCard(w http.ResponseWriter, r *http.Request, u *domain.User, id int64, href string) {
	ctx := r.Context()
	switch r.Method {
	case http.MethodOptions:
		carddavOptions(w)
	case http.MethodGet, "PROPFIND":
		c, err := s.findContact(ctx, u.ID, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/vcard; charset=utf-8")
			w.Header().Set("ETag", carddavETag(c))
			_, _ = w.Write([]byte(contactToVCF(c)))
			return
		}
		s.carddavMultistatus(w, []carddavRes{{Href: href, ETag: carddavETag(c), IsCard: true, VCF: contactToVCF(c)}})
	case http.MethodPut:
		data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		in, err := vcfToContact(string(data))
		if err != nil {
			http.Error(w, "Invalid vCard: "+err.Error(), http.StatusBadRequest)
			return
		}
		if _, err := s.findContact(ctx, u.ID, id); err == nil {
			c, err := s.store.UpdateContact(ctx, u.ID, u.ID, id, in)
			if err != nil {
				http.Error(w, "Internal Error", http.StatusInternalServerError)
				return
			}
			w.Header().Set("ETag", carddavETag(c))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		c, err := s.store.CreateContactAt(ctx, u.ID, u.ID, id, in)
		if err != nil {
			if errors.Is(err, store.ErrConflict) {
				http.Error(w, "Contact email already exists", http.StatusConflict)
				return
			}
			http.Error(w, "Internal Error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("ETag", carddavETag(c))
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		if err := s.store.DeleteContact(ctx, u.ID, u.ID, id); err != nil {
			if err == store.ErrNotFound {
				http.NotFound(w, r)
				return
			}
			http.Error(w, "Internal Error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

// listAllContacts 分页取回用户全部联系人(单页上限 200,循环直到取完)。
func (s *Server) listAllContacts(ctx context.Context, userID int64) ([]store.Contact, error) {
	var all []store.Contact
	for page := 1; ; page++ {
		cs, err := s.store.ListContacts(ctx, userID, page, 200)
		if err != nil {
			return nil, err
		}
		all = append(all, cs...)
		if len(cs) < 200 {
			return all, nil
		}
	}
}

// findContact 按 ID 在用户通讯录中查找联系人(分页遍历全部,不受单页上限影响)。
func (s *Server) findContact(ctx context.Context, userID, id int64) (*store.Contact, error) {
	all, err := s.listAllContacts(ctx, userID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, store.ErrNotFound
}

// carddavPropfindPrincipal 应答 principal 集合的 PROPFIND。
func (s *Server) carddavPropfindPrincipal(w http.ResponseWriter, r *http.Request, email, abHome string) {
	s.carddavMultistatus(w, []carddavRes{{
		Href:        r.URL.Path,
		IsPrincipal: true,
		Principal:   "/carddav/" + email + "/",
		ABHome:      abHome,
	}})
}

// carddavPropfindBook 应答地址簿集合的 PROPFIND(Depth 1 时附名片列表)。
func (s *Server) carddavPropfindBook(w http.ResponseWriter, r *http.Request, u *domain.User, abHome string) {
	out := []carddavRes{{Href: abHome, IsBook: true}}
	if r.Header.Get("Depth") != "0" {
		cs, err := s.listAllContacts(r.Context(), u.ID)
		if err != nil {
			http.Error(w, "Internal Error", http.StatusInternalServerError)
			return
		}
		for i := range cs {
			out = append(out, carddavRes{
				Href:   fmt.Sprintf("%s%d.vcf", abHome, cs[i].ID),
				ETag:   carddavETag(&cs[i]),
				IsCard: true,
			})
		}
	}
	s.carddavMultistatus(w, out)
}

// handleCardDAVReport 处理 REPORT addressbook-multiget(按 href 批量取名片数据)。
func (s *Server) handleCardDAVReport(w http.ResponseWriter, r *http.Request, u *domain.User) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	cs, err := s.listAllContacts(r.Context(), u.ID)
	if err != nil {
		http.Error(w, "Internal Error", http.StatusInternalServerError)
		return
	}
	byID := make(map[int64]*store.Contact, len(cs))
	for i := range cs {
		byID[cs[i].ID] = &cs[i]
	}
	var out []carddavRes
	for _, href := range extractHrefs(string(body)) {
		name := href
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(name, ".vcf"), 10, 64)
		if err != nil {
			continue
		}
		if c, ok := byID[id]; ok {
			out = append(out, carddavRes{Href: href, ETag: carddavETag(c), IsCard: true, VCF: contactToVCF(c)})
		} else {
			out = append(out, carddavRes{Href: href, NotFound: true})
		}
	}
	s.carddavMultistatus(w, out)
}

// carddavRes 是 multistatus 中的一个响应条目。
type carddavRes struct {
	Href        string
	ETag        string
	VCF         string
	IsPrincipal bool
	IsBook      bool
	IsCard      bool
	NotFound    bool
	Principal   string
	ABHome      string
}

// carddavMultistatus 输出 207 Multi-Status XML。
func (s *Server) carddavMultistatus(w http.ResponseWriter, ress []carddavRes) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	b.WriteString(`<D:multistatus xmlns:D="DAV:" xmlns:CR="urn:ietf:params:xml:ns:carddav">` + "\n")
	for _, r := range ress {
		b.WriteString("<D:response>\n")
		b.WriteString("<D:href>" + xmlEscape(r.Href) + "</D:href>\n")
		if r.NotFound {
			b.WriteString("<D:status>HTTP/1.1 404 Not Found</D:status>\n")
			b.WriteString("</D:response>\n")
			continue
		}
		b.WriteString("<D:propstat>\n<D:prop>\n")
		switch {
		case r.IsPrincipal:
			b.WriteString(`<D:resourcetype><D:principal/></D:resourcetype>` + "\n")
			b.WriteString("<D:displayname>MawtEmail</D:displayname>\n")
			b.WriteString(`<D:current-user-principal><D:href>` + xmlEscape(r.Principal) + `</D:href></D:current-user-principal>` + "\n")
			b.WriteString(`<CR:addressbook-home-set><D:href>` + xmlEscape(r.ABHome) + `</D:href></CR:addressbook-home-set>` + "\n")
		case r.IsBook:
			b.WriteString(`<D:resourcetype><D:collection/><CR:addressbook/></D:resourcetype>` + "\n")
			b.WriteString("<D:displayname>Contacts</D:displayname>\n")
		case r.IsCard:
			b.WriteString(`<D:resourcetype/>` + "\n")
			b.WriteString("<D:getetag>" + xmlEscape(r.ETag) + "</D:getetag>\n")
			b.WriteString("<D:getcontenttype>text/vcard; charset=utf-8</D:getcontenttype>\n")
			if r.VCF != "" {
				b.WriteString("<CR:address-data>" + xmlEscape(r.VCF) + "</CR:address-data>\n")
			}
		}
		b.WriteString("</D:prop>\n<D:status>HTTP/1.1 200 OK</D:status>\n</D:propstat>\n</D:response>\n")
	}
	b.WriteString("</D:multistatus>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write([]byte(b.String()))
}

// carddavETag 生成名片 ETag(id + 更新时间)。
func carddavETag(c *store.Contact) string {
	return fmt.Sprintf(`"%d-%d"`, c.ID, c.UpdatedAt.Unix())
}

// ---------------------------------------------------------------------------
// vCard 序列化/解析(最小实现:v3.0,单名片)
// ---------------------------------------------------------------------------

// contactToVCF 把联系人序列化为 vCard 3.0 文本。
func contactToVCF(c *store.Contact) string {
	name := c.Name
	if name == "" {
		name = c.Email
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCARD\r\n")
	b.WriteString("VERSION:3.0\r\n")
	b.WriteString(fmt.Sprintf("UID:%d@mawtemail\r\n", c.ID))
	b.WriteString("FN:" + vcfEscape(name) + "\r\n")
	b.WriteString("N:" + vcfEscape(name) + ";;;;\r\n")
	b.WriteString("EMAIL;TYPE=INTERNET:" + c.Email + "\r\n")
	if c.Phone != "" {
		b.WriteString("TEL;TYPE=CELL:" + vcfEscape(c.Phone) + "\r\n")
	}
	if c.Company != "" {
		b.WriteString("ORG:" + vcfEscape(c.Company) + "\r\n")
	}
	if c.Birthday != nil {
		b.WriteString("BDAY:" + c.Birthday.Format("20060102") + "\r\n")
	}
	note := c.Note
	if note == "" {
		note = carddavProdNote
	}
	b.WriteString("NOTE:" + vcfEscape(note) + "\r\n")
	b.WriteString("END:VCARD\r\n")
	return b.String()
}

func vcfEscape(s string) string {
	return strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\n", "\\n", "\r", "").Replace(s)
}

// vcfToContact 解析 vCard 中的 EMAIL/FN/N/TEL/ORG/NOTE(EMAIL 必填)。
func vcfToContact(data string) (store.ContactInput, error) {
	var in store.ContactInput
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	var unfolded []string
	for _, ln := range lines {
		if (strings.HasPrefix(ln, " ") || strings.HasPrefix(ln, "\t")) && len(unfolded) > 0 {
			unfolded[len(unfolded)-1] += strings.TrimLeft(ln, " \t")
			continue
		}
		unfolded = append(unfolded, ln)
	}
	for _, ln := range unfolded {
		i := strings.Index(ln, ":")
		if i <= 0 {
			continue
		}
		key, value := strings.ToUpper(ln[:i]), ln[i+1:]
		switch {
		case key == "EMAIL" || strings.HasPrefix(key, "EMAIL;"):
			if in.Email == "" {
				in.Email = strings.TrimSpace(value)
			}
		case key == "FN" && in.Name == "":
			in.Name = unescapeICS(value)
		case key == "N" && in.Name == "":
			if p := strings.SplitN(value, ";", 2); len(p) > 0 {
				in.Name = unescapeICS(strings.TrimSpace(p[0]))
			}
		case key == "TEL" || strings.HasPrefix(key, "TEL;"):
			if in.Phone == "" {
				in.Phone = strings.TrimPrefix(strings.TrimSpace(value), "tel:")
			}
		case key == "ORG":
			if in.Company == "" {
				in.Company = unescapeICS(value)
			}
		case key == "BDAY":
			if in.Birthday == nil {
				if d, err := time.Parse("20060102", strings.TrimSpace(value)); err == nil {
					in.Birthday = &d
				}
			}
		case key == "NOTE":
			if in.Note == "" {
				n := unescapeICS(value)
				// 跳过服务端内部生成的 NOTE 占位
				if n != carddavProdNote {
					in.Note = n
				}
			}
		}
	}
	if in.Email == "" || !strings.Contains(in.Email, "@") {
		return in, fmt.Errorf("缺少 EMAIL 属性")
	}
	return in, nil
}
