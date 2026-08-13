package api

import (
	"net/http"
	"strings"
)

// Identity 是用户可用的发件人身份(主邮箱 + 其域下活动别名)。
type Identity struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Primary     bool   `json:"primary"`
}

// handleIdentities 返回当前用户可用的发件人身份列表(写信发件人下拉用)。
func (s *Server) handleIdentities(w http.ResponseWriter, r *http.Request) {
	u, domainName, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	main := u.Email(domainName)
	out := []Identity{{Email: main, DisplayName: u.DisplayName, Primary: true}}
	// 该域下的活动别名,目标为本人时可用作发件身份
	if aliases, err := s.store.ListAliasesByDomain(r.Context(), u.DomainID); err == nil {
		for _, a := range aliases {
			if a.IsActive && strings.EqualFold(a.TargetAddress, main) {
				out = append(out, Identity{Email: a.LocalPart + "@" + domainName, DisplayName: a.LocalPart})
			}
		}
	}
	writeList(w, out)
}

// senderAllowed 校验发件地址归属:本人主邮箱或本人域下活动别名。
func (s *Server) senderAllowed(r *http.Request, userID int64, addr string) bool {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" {
		return false
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), emailFromClaims(r))
	if err != nil {
		return false
	}
	if addr == strings.ToLower(u.Email(domainName)) {
		return true
	}
	aliases, err := s.store.ListAliasesByDomain(r.Context(), u.DomainID)
	if err != nil {
		return false
	}
	for _, a := range aliases {
		if a.IsActive && strings.EqualFold(a.TargetAddress, u.Email(domainName)) &&
			strings.EqualFold(a.LocalPart+"@"+domainName, addr) {
			return true
		}
	}
	return false
}

// identityOf 返回发件身份(From 头:有显示名时用 "Name <email>",否则裸地址)。
func identityOf(addr string, identities []Identity) string {
	for _, id := range identities {
		if strings.EqualFold(id.Email, addr) && id.DisplayName != "" {
			return id.DisplayName + " <" + addr + ">"
		}
	}
	return addr
}
