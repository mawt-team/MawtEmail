package api

import (
	"net/http"
	"sort"

	"github.com/mawtemail/mawtemail/internal/auth"
)

// storageUserUsage 是单用户的配额用量(存储汇总排名用)。
type storageUserUsage struct {
	Email      string `json:"email"`
	UsedBytes  int64  `json:"used_bytes"`
	QuotaBytes int64  `json:"quota_bytes"`
}

// quotaBucket 是配额档位统计(概览页配额分布用)。
// Label 为稳定键,展示文案由管理端 i18n 映射:unlimited=不限,
// le1=≤1GB, 1to5=1-5GB, 5to20=5-20GB, 20to50=20-50GB, gt50=>50GB。
type quotaBucket struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// quotaTier 判断单个用户的配额档位(字节)。
func quotaTier(q int64) string {
	const (
		gb1  = 1 << 30
		gb5  = 5 << 30
		gb20 = 20 << 30
		gb50 = 50 << 30
	)
	switch {
	case q <= 0:
		return "unlimited"
	case q <= gb1:
		return "le1"
	case q <= gb5:
		return "1to5"
	case q <= gb20:
		return "5to20"
	case q <= gb50:
		return "20to50"
	default:
		return "gt50"
	}
}

// handleAdminStorageSummary 返回存储汇总:总用量/总配额/用户数/用量 Top + 归档策略概览。
// 域范围过滤:非全局身份只统计其可访问域。
func (s *Server) handleAdminStorageSummary(w http.ResponseWriter, r *http.Request) {
	// 域 ID → 域名映射(拼用户邮箱用)
	ds, err := s.store.ListDomains(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询域失败")
		return
	}
	domainName := map[int64]string{}
	for _, d := range ds {
		domainName[d.ID] = d.Name
	}

	// 确定可访问域列表
	p := permsFrom(r)
	var domainIDs []int64
	if p.Global(auth.PermUsersRead) {
		for _, d := range ds {
			domainIDs = append(domainIDs, d.ID)
		}
	} else {
		for _, d := range p[auth.PermUsersRead] {
			if d != 0 {
				domainIDs = append(domainIDs, d)
			}
		}
	}

	var totalUsed, totalQuota, userCount int64
	top := []storageUserUsage{}
	// 配额统计:档位分布 / 无限额 / 接近配额(80%-100%) / 已超配额
	var unlimitedCount, nearFullCount, overQuotaCount int64
	bucketCount := map[string]int64{}
	for _, did := range domainIDs {
		us, err := s.store.ListUsersByDomain(r.Context(), did)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "查询用户失败")
			return
		}
		for _, u := range us {
			userCount++
			totalUsed += u.UsedBytes
			totalQuota += u.QuotaBytes
			top = append(top, storageUserUsage{
				Email:      u.LocalPart + "@" + domainName[did],
				UsedBytes:  u.UsedBytes,
				QuotaBytes: u.QuotaBytes,
			})
			if u.QuotaBytes <= 0 {
				unlimitedCount++
			}
			if u.QuotaBytes > 0 {
				if u.UsedBytes > u.QuotaBytes {
					overQuotaCount++
				} else if u.UsedBytes*10 >= u.QuotaBytes*8 {
					nearFullCount++
				}
			}
			bucketCount[quotaTier(u.QuotaBytes)]++
		}
	}
	buckets := []quotaBucket{}
	for _, label := range []string{"unlimited", "le1", "1to5", "5to20", "20to50", "gt50"} {
		buckets = append(buckets, quotaBucket{Label: label, Count: bucketCount[label]})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].UsedBytes > top[j].UsedBytes })
	if len(top) > 10 {
		top = top[:10]
	}

	archiveCount, err := s.store.CountArchiveUsers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "统计归档策略失败")
		return
	}
	// 归档策略概览(复用定时归档任务的查询,转邮箱字符串)
	archiveUsers := []map[string]any{}
	if aus, aerr := s.store.ListArchiveUsers(r.Context()); aerr == nil {
		for _, a := range aus {
			archiveUsers = append(archiveUsers, map[string]any{
				"user_id": a.UserID,
				"email":   a.LocalPart + "@" + a.DomainName,
				"days":    a.ArchiveDays,
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"domain_count":      len(domainIDs),
		"user_count":        userCount,
		"total_used":        totalUsed,
		"total_quota":       totalQuota,
		"top_users":         top,
		"archive_count":     archiveCount,
		"archive_users":     archiveUsers,
		"unlimited_count":   unlimitedCount,
		"near_full_count":   nearFullCount,
		"over_quota_count":  overQuotaCount,
		"quota_buckets":     buckets,
	})
}
