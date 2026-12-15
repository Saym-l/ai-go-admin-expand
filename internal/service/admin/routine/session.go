package routine

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
)

// SessionService 在线会话（登录设备）服务
type SessionService struct{}

// NewSessionService 创建在线会话服务实例
func NewSessionService() *SessionService {
	return &SessionService{}
}

// ListFilter 会话列表筛选参数（与通用表格过滤协议一致，内存求值）
type ListFilter struct {
	Page   int                  `json:"page"`
	Limit  int                  `json:"limit"`
	Sort   string               `json:"sort"`
	Order  string               `json:"order"`
	Wheres []service.WhereGroup `json:"wheres"`
}

// List 列出全部管理员账号的在线会话，内存完成筛选/排序/分页，返回当前页与总数
func (s *SessionService) List(ctx context.Context, currentToken string, filter ListFilter) ([]*dto.SessionItem, int64, error) {
	tokens, err := token.Manager().ListAll(ctx, token.TypeAdminLogin)
	if err != nil {
		return nil, 0, err
	}

	now := time.Now()
	currentHash := token.Hash(currentToken)
	alive := make([]*model.Token, 0, len(tokens))
	userIDs := make(map[uint]struct{})
	for _, tk := range tokens {
		// redis 索引中可能残留刚过期但 TTL 尚未淘汰边界的令牌，统一按过期时间过滤
		if !now.Before(tk.ExpiredAt) {
			continue
		}
		alive = append(alive, tk)
		userIDs[tk.UserID] = struct{}{}
	}

	// 批量补全会话所属管理员的账号信息
	admins := make(map[uint]model.Admin, len(userIDs))
	if len(userIDs) > 0 {
		ids := make([]uint, 0, len(userIDs))
		for id := range userIDs {
			ids = append(ids, id)
		}
		rows, err := gorm.G[model.Admin](database.DB()).
			Select("id", "username", "nickname").
			Where("id IN ?", ids).
			Find(ctx)
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			admins[row.ID] = row
		}
	}

	items := make([]*dto.SessionItem, 0, len(alive))
	for _, tk := range alive {
		item := newSessionItem(tk, tk.Token == currentHash)
		if admin, ok := admins[tk.UserID]; ok {
			item.Username = admin.Username
			item.Nickname = admin.Nickname
		}
		items = append(items, item)
	}

	// 内存筛选（操作符集仅为会话页列声明的子集：eq/ILIKE/BETWEEN）
	filtered := make([]*dto.SessionItem, 0, len(items))
	for _, item := range items {
		if matchWhereGroups(item, filter.Wheres) {
			filtered = append(filtered, item)
		}
	}

	sortItems(filtered, filter.Sort, filter.Order)

	total := int64(len(filtered))
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 {
		filter.Limit = 10
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	maxPage := int((1<<63-1)/int64(filter.Limit)) - 1
	if filter.Page > maxPage {
		return []*dto.SessionItem{}, total, nil
	}
	start := (filter.Page - 1) * filter.Limit
	if start >= len(filtered) {
		return []*dto.SessionItem{}, total, nil
	}
	end := start + filter.Limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[start:end], total, nil
}

// Delete 下线指定会话（按令牌哈希），权限由路由节点的权限中间件控制
func (s *SessionService) Delete(ctx context.Context, hash string) error {
	return token.Manager().DeleteHashed(ctx, hash)
}

// DeleteByUser 下线指定管理员的全部会话，返回下线数量
func (s *SessionService) DeleteByUser(ctx context.Context, userID uint) (int, error) {
	tokens, err := token.Manager().ListByUser(ctx, userID, token.TypeAdminLogin)
	if err != nil {
		return 0, err
	}

	now := time.Now()
	count := 0
	for _, tk := range tokens {
		if !now.Before(tk.ExpiredAt) {
			continue
		}
		if err := token.Manager().DeleteHashed(ctx, tk.Token); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// newSessionItem 将令牌模型转换为会话信息 DTO，解析 UA 提取浏览器/操作系统/设备类型
func newSessionItem(tk *model.Token, current bool) *dto.SessionItem {
	item := &dto.SessionItem{
		ID:        tk.Token,
		AdminID:   tk.UserID,
		IP:        tk.IP,
		UserAgent: tk.UserAgent,
		Device:    "unknown",
		Current:   current,
		CreatedAt: tk.CreatedAt,
		ExpiredAt: tk.ExpiredAt,
	}
	if tk.UserAgent == "" {
		return item
	}

	item.Browser, item.OS, item.Device = util.ParseUserAgent(tk.UserAgent)
	return item
}

// sortableFields 允许排序的字段白名单（防注入，同时限制无意义排序）
var sortableFields = map[string]func(*dto.SessionItem) string{
	"username": func(i *dto.SessionItem) string { return i.Username },
	"ip":       func(i *dto.SessionItem) string { return i.IP },
}

// sortItems 内存排序；时间字段默认按登录时间倒序
func sortItems(items []*dto.SessionItem, field, order string) {
	desc := order != "asc"
	lessTime := func(a, b time.Time) bool {
		if desc {
			return a.After(b)
		}
		return a.Before(b)
	}

	switch field {
	case "expired_at":
		sort.SliceStable(items, func(i, j int) bool { return lessTime(items[i].ExpiredAt, items[j].ExpiredAt) })
	case "username", "ip":
		getter := sortableFields[field]
		sort.SliceStable(items, func(i, j int) bool {
			if desc {
				return getter(items[i]) > getter(items[j])
			}
			return getter(items[i]) < getter(items[j])
		})
	default:
		// created_at 为默认排序字段
		sort.SliceStable(items, func(i, j int) bool { return lessTime(items[i].CreatedAt, items[j].CreatedAt) })
	}
}

// matchWhereGroups 组间 AND、组内按 Or 决定连接方式，与通用服务的条件语义一致
func matchWhereGroups(item *dto.SessionItem, groups []service.WhereGroup) bool {
	for _, group := range groups {
		if len(group.Wheres) == 0 {
			continue
		}
		if group.Or {
			matched := false
			for _, w := range group.Wheres {
				if matchWhere(item, w) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		} else {
			for _, w := range group.Wheres {
				if !matchWhere(item, w) {
					return false
				}
			}
		}
	}
	return true
}

// matchWhere 单条件内存求值，仅支持会话页列声明的操作符子集（eq/ILIKE/BETWEEN），未知操作符按不匹配处理
func matchWhere(item *dto.SessionItem, w service.Where) bool {
	value := fmt.Sprint(w.Value)
	// 操作符大小写敏感，与通用服务约定一致：eq 小写、ILIKE/BETWEEN 大写
	switch w.Operator {
	case "eq":
		return fieldString(item, w.Field) == value
	case "ILIKE":
		return strings.Contains(strings.ToLower(fieldString(item, w.Field)), strings.ToLower(value))
	case "BETWEEN":
		start, end, ok := strings.Cut(value, ",")
		if !ok {
			return false
		}
		return matchBetween(item, w.Field, strings.TrimSpace(start), strings.TrimSpace(end))
	}
	return false
}

// fieldString 取会话条目的字符串类型字段值
func fieldString(item *dto.SessionItem, field string) string {
	switch field {
	case "username":
		return item.Username
	case "nickname":
		return item.Nickname
	case "ip":
		return item.IP
	case "browser":
		return item.Browser
	case "os":
		return item.OS
	case "device":
		return item.Device
	case "user_agent":
		return item.UserAgent
	}
	return ""
}

// matchBetween 范围匹配：时间字段按 "2006-01-02 15:04:05" 解析，其余按字符串字典序
func matchBetween(item *dto.SessionItem, field, start, end string) bool {
	var tv time.Time
	switch field {
	case "created_at":
		tv = item.CreatedAt
	case "expired_at":
		tv = item.ExpiredAt
	default:
		v := fieldString(item, field)
		return (start == "" || v >= start) && (end == "" || v <= end)
	}

	const layout = "2006-01-02 15:04:05"
	if start != "" {
		st, err := time.ParseInLocation(layout, start, time.Local)
		if err != nil || tv.Before(st) {
			return false
		}
	}
	if end != "" {
		et, err := time.ParseInLocation(layout, end, time.Local)
		if err != nil || tv.After(et) {
			return false
		}
	}
	return true
}
