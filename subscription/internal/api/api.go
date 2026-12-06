package api

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"alist-subscription/internal/store"
)

type api struct {
	store     *store.Store
	adminUser string
	adminPass string
	adminHTML string
	homeHTML  string
	uploadDir string
	mu        sync.Mutex
	sessions  map[string]int64
}

func New(st *store.Store, adminUser, adminPass, adminHTML, homeHTML string, assetsFS embed.FS, uploadDir string) http.Handler {
	a := &api{
		store:     st,
		adminUser: adminUser,
		adminPass: adminPass,
		adminHTML: adminHTML,
		homeHTML:  homeHTML,
		uploadDir: uploadDir,
		sessions:  make(map[string]int64),
	}
	mux := http.NewServeMux()

	// public endpoints
	mux.HandleFunc("POST /api/v1/activate", a.handleActivate)
	mux.HandleFunc("POST /api/v1/change-phone", a.handleChangePhone)
	mux.HandleFunc("GET /api/v1/startup-contact", a.handleStartupContact)
	mux.HandleFunc("GET /api/v1/site-info", a.handleSiteInfo)
	mux.HandleFunc("GET /api/v1/info", a.handleInfo)
	mux.HandleFunc("POST /api/v1/admin/login", a.handleAdminLogin)
	mux.HandleFunc("GET /api/v1/admin/login-config", a.handleAdminLoginConfig)
	mux.HandleFunc("GET /sub", a.handleSub)
	mux.HandleFunc("GET /sites/{id}", a.handleSite)
	mux.HandleFunc("GET /cms/vod", a.handleCmsVod)
	mux.HandleFunc("GET /play/{id}", a.handlePlay)
	mux.HandleFunc("GET /api/v1/version", a.handleVersionCheck)
	mux.HandleFunc("GET /download/{name}", a.handleDownloadFile)
	mux.HandleFunc("GET /live-images/{name}", a.handleLiveImage)

	// web admin
	mux.HandleFunc("GET /{$}", a.handleHomePage)
	mux.HandleFunc("GET /admin", a.handleAdminPage)

	assets, err := fs.Sub(assetsFS, "web/assets")
	if err == nil {
		mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assets))))
	}

	// admin endpoints
	mux.HandleFunc("POST /admin/plans", a.admin(a.handleCreatePlan))
	mux.HandleFunc("GET /admin/plans", a.admin(a.handleListPlans))
	mux.HandleFunc("DELETE /admin/plans/{id}", a.admin(a.handleDeletePlan))
	mux.HandleFunc("POST /admin/codes", a.admin(a.handleGenerateCodes))
	mux.HandleFunc("GET /admin/codes", a.admin(a.handleListCodes))
	mux.HandleFunc("POST /admin/codes/bulk-delete", a.admin(a.handleBulkDeleteCodes))
	mux.HandleFunc("DELETE /admin/codes/{code}", a.admin(a.handleDeleteCode))
	mux.HandleFunc("POST /admin/codes/{code}/plan", a.admin(a.handleUpdateCodePlan))
	mux.HandleFunc("POST /admin/devices/{id}/ban", a.admin(a.handleBanDevice(true)))
	mux.HandleFunc("POST /admin/devices/{id}/unban", a.admin(a.handleBanDevice(false)))
	mux.HandleFunc("POST /admin/devices/{id}/extend", a.admin(a.handleExtendDevice))
	mux.HandleFunc("POST /admin/devices/{id}/plan", a.admin(a.handleSetDevicePlan))
	mux.HandleFunc("POST /admin/devices/{id}/rebind", a.admin(a.handleSetDeviceRebind))
	mux.HandleFunc("POST /admin/devices/{id}/live", a.admin(a.handleSetDeviceLiveSource))
	mux.HandleFunc("POST /admin/devices/bulk-delete", a.admin(a.handleBulkDeleteDevices))
	mux.HandleFunc("DELETE /admin/devices/{id}", a.admin(a.handleDeleteDevice))
	mux.HandleFunc("GET /admin/devices", a.admin(a.handleListDevices))
	mux.HandleFunc("GET /admin/settings", a.admin(a.handleGetSettings))
	mux.HandleFunc("POST /admin/settings/delete-password", a.admin(a.handleSetDeletePassword))
	mux.HandleFunc("POST /admin/settings/admin-password", a.admin(a.handleSetAdminPassword))
	mux.HandleFunc("POST /admin/settings/contact", a.admin(a.handleSetContacts))
	mux.HandleFunc("POST /admin/settings/startup-contact", a.admin(a.handleSetStartupContacts))
	mux.HandleFunc("POST /admin/settings/site-info", a.admin(a.handleSetSiteInfo))
	mux.HandleFunc("POST /admin/settings/home-enabled", a.admin(a.handleSetHomeEnabled))
	mux.HandleFunc("GET /admin/settings/totp", a.admin(a.handleGetTOTPStatus))
	mux.HandleFunc("POST /admin/settings/totp/setup", a.admin(a.handleTOTPSetup))
	mux.HandleFunc("POST /admin/settings/totp/enable", a.admin(a.handleTOTPEnable))
	mux.HandleFunc("POST /admin/settings/totp/disable", a.admin(a.handleTOTPDisable))
	mux.HandleFunc("POST /admin/sites", a.admin(a.handleCreateSite))
	mux.HandleFunc("GET /admin/sites", a.admin(a.handleListSites))
	mux.HandleFunc("GET /admin/videos", a.admin(a.handleListVideos))
	mux.HandleFunc("POST /admin/videos", a.admin(a.handleCreateVideo))
	mux.HandleFunc("POST /admin/videos/{id}/enabled", a.admin(a.handleSetVideoEnabled))
	mux.HandleFunc("DELETE /admin/videos/{id}", a.admin(a.handleDeleteVideo))
	mux.HandleFunc("GET /admin/categories", a.admin(a.handleListCategories))
	mux.HandleFunc("POST /admin/categories", a.admin(a.handleCreateCategory))
	mux.HandleFunc("POST /admin/categories/{id}/enabled", a.admin(a.handleSetCategoryEnabled))
	mux.HandleFunc("DELETE /admin/categories/{id}", a.admin(a.handleDeleteCategory))
	mux.HandleFunc("GET /admin/lives", a.admin(a.handleListLiveSources))
	mux.HandleFunc("POST /admin/lives", a.admin(a.handleCreateLiveSource))
	mux.HandleFunc("POST /admin/lives/upload-image", a.admin(a.handleUploadLiveImage))
	mux.HandleFunc("GET /admin/lives/images", a.admin(a.handleListLiveImages))
	mux.HandleFunc("POST /admin/lives/{id}/enabled", a.admin(a.handleSetLiveSourceEnabled))
	mux.HandleFunc("DELETE /admin/lives/{id}", a.admin(a.handleDeleteLiveSource))
	mux.HandleFunc("GET /admin/stats", a.admin(a.handleStats))
	mux.HandleFunc("GET /admin/version", a.admin(a.handleGetAppVersion))
	mux.HandleFunc("POST /admin/version", a.admin(a.handleSetAppVersion))
	mux.HandleFunc("POST /admin/version/upload", a.admin(a.handleUploadApp))

	return withLogging(withCORS(mux))
}

func (a *api) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(a.adminHTML))
}

func (a *api) handleHomePage(w http.ResponseWriter, r *http.Request) {
	enabled, _ := a.store.GetSetting("site_home_enabled")
	if enabled == "0" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(a.homeHTML))
}

func (a *api) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	pass := a.adminPass
	if dbPass, err := a.store.GetSetting("admin_password"); err == nil && dbPass != "" {
		pass = dbPass
	}
	if req.Username != a.adminUser || req.Password != pass {
		writeError(w, http.StatusUnauthorized, "账号或密码错误")
		return
	}
	if enabled, _ := a.store.GetSetting("totp_enabled"); enabled == "1" {
		secret, _ := a.store.GetSetting("totp_secret")
		if secret == "" || !verifyTOTP(secret, req.Code) {
			writeError(w, http.StatusForbidden, "谷歌验证码错误")
			return
		}
	}
	token, err := newSessionToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "生成登录凭证失败")
		return
	}
	expire := time.Now().Add(24 * time.Hour).Unix()
	a.mu.Lock()
	a.sessions[token] = expire
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "expire_at": expire})
}

func (a *api) handleAdminLoginConfig(w http.ResponseWriter, r *http.Request) {
	enabled, _ := a.store.GetSetting("totp_enabled")
	writeJSON(w, http.StatusOK, map[string]any{"totp_enabled": enabled == "1"})
}

// ---------- public handlers ----------

func (a *api) handleActivate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code     string `json:"code"`
		DeviceID string `json:"device_id"`
		Phone    string `json:"phone"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	plan, expireAt, token, err := a.store.Activate(strings.TrimSpace(req.Code), strings.TrimSpace(req.DeviceID), req.Phone)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	boundPhone, _ := a.store.DevicePhone(strings.TrimSpace(req.DeviceID))
	writeJSON(w, http.StatusOK, map[string]any{
		"token":     token,
		"plan":      plan.ID,
		"plan_name": plan.Name,
		"expire_at": expireAt,
		"phone":     boundPhone,
	})
}

func (a *api) handleInfo(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	deviceID, err := a.store.DeviceIDByToken(token)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if status, err := a.store.DeviceStatus(deviceID); err == nil && status == "banned" {
		writeError(w, http.StatusForbidden, "设备已被封禁")
		return
	}
	sub, err := a.store.GetSubscription(deviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	isFree := true
	planID, planName := "", ""
	var expireAt int64
	if sub != nil {
		planID = sub.PlanID
		planName = sub.PlanName
		expireAt = sub.ExpireAt
		if expireAt > time.Now().Unix() {
			if plan, err := a.store.GetPlan(sub.PlanID); err == nil && plan != nil && plan.ID != "free" && plan.PriceCents > 0 {
				isFree = false
			}
		}
	}
	qq, _ := a.store.GetSetting("startup_contact_qq")
	tg, _ := a.store.GetSetting("startup_contact_tg")
	wechat, _ := a.store.GetSetting("startup_contact_wechat")
	if qq == "" {
		qq, _ = a.store.GetSetting("contact_qq")
	}
	if tg == "" {
		tg, _ = a.store.GetSetting("contact_tg")
	}
	if wechat == "" {
		wechat, _ = a.store.GetSetting("contact_wechat")
	}
	phone, _ := a.store.DevicePhone(deviceID)
	liveSources, _ := a.store.ListDeviceLiveSources(deviceID)
	hasLiveSource := false
	liveSourceID, liveSourceName := "", ""
	liveArr := make([]map[string]any, 0, len(liveSources))
	for _, liveSource := range liveSources {
		if !liveSource.Enabled {
			continue
		}
		if !hasLiveSource {
			liveSourceID = liveSource.ID
			liveSourceName = liveSource.Name
			hasLiveSource = true
		}
		liveArr = append(liveArr, map[string]any{
			"id":      liveSource.ID,
			"name":    liveSource.Name,
			"pic":     liveSource.Pic,
			"url":     liveSource.URL,
			"enabled": true,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id":        deviceID,
		"plan":             planID,
		"plan_name":        planName,
		"expire_at":        expireAt,
		"is_free":          isFree,
		"contact_qq":       qq,
		"contact_tg":       tg,
		"contact_wechat":   wechat,
		"phone":            phone,
		"has_live_source":  hasLiveSource,
		"live_source_id":   liveSourceID,
		"live_source_name": liveSourceName,
		"live_sources":     liveArr,
	})
}

func (a *api) handleChangePhone(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
		Phone string `json:"phone"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	deviceID, err := a.store.DeviceIDByToken(strings.TrimSpace(req.Token))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	sub, err := a.store.GetSubscription(deviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if sub == nil || sub.ExpireAt <= time.Now().Unix() {
		writeError(w, http.StatusForbidden, "订阅已过期")
		return
	}
	phone, err := a.store.ChangeDevicePhone(deviceID, req.Phone)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "phone": phone})
}

func (a *api) handleStartupContact(w http.ResponseWriter, r *http.Request) {
	qq, _ := a.store.GetSetting("startup_contact_qq")
	tg, _ := a.store.GetSetting("startup_contact_tg")
	wechat, _ := a.store.GetSetting("startup_contact_wechat")
	writeJSON(w, http.StatusOK, map[string]any{
		"qq":     qq,
		"tg":     tg,
		"wechat": wechat,
	})
}

func (a *api) handleSiteInfo(w http.ResponseWriter, r *http.Request) {
	copyright, _ := a.store.GetSetting("site_copyright")
	icpNumber, _ := a.store.GetSetting("site_icp_number")
	icpURL, _ := a.store.GetSetting("site_icp_url")
	policeNumber, _ := a.store.GetSetting("site_police_number")
	policeURL, _ := a.store.GetSetting("site_police_url")
	writeJSON(w, http.StatusOK, map[string]any{
		"copyright":     copyright,
		"icp_number":    icpNumber,
		"icp_url":       icpURL,
		"police_number": policeNumber,
		"police_url":    policeURL,
	})
}

// deviceMembership 返回设备是否免费以及是否识别到了设备。
// 未带 token 的旧客户端视为未知，保持原有完整权限。
func (a *api) deviceMembership(token string) (isFree bool, known bool) {
	if strings.TrimSpace(token) == "" {
		return false, false
	}
	deviceID, err := a.store.DeviceIDByToken(token)
	if err != nil {
		return false, false
	}
	sub, err := a.store.GetSubscription(deviceID)
	if err != nil || sub == nil || sub.ExpireAt <= time.Now().Unix() {
		return true, true
	}
	plan, err := a.store.GetPlan(sub.PlanID)
	if err != nil || plan == nil {
		return true, true
	}
	return plan.ID == "free" || plan.PriceCents == 0, true
}

func (a *api) handleSub(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	sub, err := a.store.ResolveToken(token)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	plan, err := a.store.GetPlan(sub.PlanID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sites, err := a.store.SitesByGroups(plan.SiteGroups)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	base := baseURL(r)
	urls := make([]map[string]string, 0, len(sites))
	for _, s := range sites {
		urls = append(urls, map[string]string{
			"name": s.Name,
			"url":  fmt.Sprintf("%s/sites/%s", base, s.ID),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"urls": urls})
}

func (a *api) handleSite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	token := r.URL.Query().Get("token")
	if token != "" {
		if deviceID, err := a.store.DeviceIDByToken(token); err == nil {
			if status, err := a.store.DeviceStatus(deviceID); err == nil && status == "banned" {
				writeError(w, http.StatusForbidden, "设备已被封禁")
				return
			}
		}
	}
	cfg, enabled, err := a.store.SiteConfig(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if cfg == "" || !enabled {
		writeError(w, http.StatusNotFound, "站点不存在")
		return
	}
	cfg = strings.ReplaceAll(cfg, "__HOST__", baseURL(r))
	if token != "" {
		cfg = injectCmsToken(cfg, token)
	}
	var lives []store.LiveSource
	bound := false
	isFree, known := a.deviceMembership(token)
	if !known || !isFree {
		if token != "" {
			deviceID := ""
			if sub, err := a.store.ResolveToken(token); err == nil && sub != nil {
				deviceID = sub.DeviceID
			} else if id, err := a.store.DeviceIDByToken(token); err == nil {
				deviceID = id
			}
			if deviceID != "" {
				if sources, err := a.store.ListDeviceLiveSources(deviceID); err == nil && len(sources) > 0 {
					bound = true
					for _, ls := range sources {
						if ls.Enabled {
							lives = append(lives, ls)
						}
					}
				}
			}
		}
	}
	// 仅无 token 的旧客户端回退到全部源；正常设备必须绑定直播源。
	if token == "" && !bound && len(lives) == 0 {
		if all, err := a.store.ListEnabledLiveSources(); err == nil {
			lives = all
		}
	}
	if len(lives) > 0 {
		cfg = injectLives(cfg, lives)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(cfg))
}

// injectCmsToken 把设备 token 写进站点配置的 CMS 接口，后续点播/分类请求即可识别会员身份。
func injectCmsToken(cfg, token string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(cfg), &obj); err != nil {
		return cfg
	}
	sites, ok := obj["sites"].([]any)
	if !ok {
		return cfg
	}
	for _, item := range sites {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		api, _ := m["api"].(string)
		if !strings.Contains(api, "/cms/vod") || strings.Contains(api, "token=") {
			continue
		}
		sep := "?"
		if strings.Contains(api, "?") {
			sep = "&"
		}
		m["api"] = api + sep + "token=" + url.QueryEscape(token)
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return cfg
	}
	return string(out)
}

func injectLives(cfg string, lives []store.LiveSource) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(cfg), &obj); err != nil {
		return cfg
	}
	liveArr := make([]map[string]any, 0, len(lives))
	for _, ls := range lives {
		liveArr = append(liveArr, map[string]any{
			"name":    ls.Name,
			"type":    "0",
			"url":     ls.URL,
			"pic":     ls.Pic,
			"enabled": true,
		})
	}
	obj["lives"] = liveArr
	out, err := json.Marshal(obj)
	if err != nil {
		return cfg
	}
	return string(out)
}

func (a *api) handleCmsVod(w http.ResponseWriter, r *http.Request) {
	ac := r.URL.Query().Get("ac")
	ids := r.URL.Query().Get("ids")
	category := r.URL.Query().Get("t")
	pg := r.URL.Query().Get("pg")
	host := baseURL(r)
	token := r.URL.Query().Get("token")
	if token != "" {
		if deviceID, err := a.store.DeviceIDByToken(token); err == nil {
			if status, err := a.store.DeviceStatus(deviceID); err == nil && status == "banned" {
				writeError(w, http.StatusForbidden, "设备已被封禁")
				return
			}
		}
	}
	isFree, known := a.deviceMembership(token)
	restrict := known && isFree
	cats, _ := a.store.ListCategories()
	hasCats := len(cats) > 0
	allowedCategory := make(map[string]bool)
	disabledCategory := make(map[string]bool)
	for _, c := range cats {
		if c.Enabled && c.Access != "member" {
			allowedCategory[c.Name] = true
		}
		if !c.Enabled {
			disabledCategory[c.Name] = true
		}
	}
	allowVideo := func(v store.Video) bool {
		if !v.Enabled || disabledCategory[v.Category] {
			return false
		}
		return !restrict || !hasCats || allowedCategory[v.Category]
	}

	// 详情：ac=detail&ids=xxx（支持逗号分隔多个 id）
	if ids != "" {
		all, err := a.store.ListVideos()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		idSet := make(map[string]bool)
		for _, id := range strings.Split(ids, ",") {
			if id = strings.TrimSpace(id); id != "" {
				idSet[id] = true
			}
		}
		var matched []store.Video
		for _, v := range all {
			if idSet[v.ID] && allowVideo(v) {
				matched = append(matched, v)
			}
		}
		if len(matched) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "not found", "list": []any{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"code": 1, "msg": "数据列表", "page": 1, "pagecount": 1, "limit": "20", "total": len(matched),
			"list": cmsList(matched, host),
		})
		return
	}

	// 分类下的视频
	var videos []store.Video
	var err error
	if category != "" {
		videos, err = a.store.VideosByCategory(category)
	} else {
		var all []store.Video
		all, err = a.store.ListVideos()
		if err == nil {
			for _, v := range all {
				if v.Enabled {
					videos = append(videos, v)
				}
			}
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(videos) > 0 {
		filtered := make([]store.Video, 0, len(videos))
		for _, v := range videos {
			if allowVideo(v) {
				filtered = append(filtered, v)
			}
		}
		videos = filtered
	}

	// 无 ac：返回分类 + 首页视频
	if ac == "" {
		categories, _ := a.store.ListEnabledCategoryNames(restrict)
		class := make([]map[string]string, 0, len(categories))
		for _, c := range categories {
			class = append(class, map[string]string{"type_id": c, "type_name": c})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"code": 1, "msg": "数据列表", "class": class, "list": cmsList(videos, host),
		})
		return
	}

	// ac=detail&t=xxx&pg=xxx 分页列表
	page := 1
	if pg != "" {
		_, _ = fmt.Sscanf(pg, "%d", &page)
	}
	if page < 1 {
		page = 1
	}
	limit := 20
	total := len(videos)
	pagecount := (total + limit - 1) / limit
	if pagecount < 1 {
		pagecount = 1
	}
	start := (page - 1) * limit
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code": 1, "msg": "数据列表",
		"page": page, "pagecount": pagecount, "limit": "20", "total": total,
		"list": cmsList(videos[start:end], host),
	})
}

func (a *api) handlePlay(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	id = strings.TrimSuffix(id, ".mp4")
	id = strings.TrimSuffix(id, ".m3u8")
	id = strings.TrimSuffix(id, ".ts")
	v, err := a.store.GetVideoByID(id)
	if err != nil || v == nil || !v.Enabled || v.FilePath == "" {
		writeError(w, http.StatusNotFound, "视频不存在")
		return
	}
	http.Redirect(w, r, escapeURL(v.FilePath), http.StatusFound)
}

func escapeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	parts := strings.Split(u.Path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	u.RawPath = strings.Join(parts, "/")
	return u.String()
}

func vodToCms(v store.Video, host string) map[string]any {
	playURL := strings.ReplaceAll(v.PlayURL, "__HOST__", host)
	return map[string]any{
		"vod_id":        v.ID,
		"vod_name":      v.Title,
		"vod_pic":       v.Cover,
		"type_name":     v.Category,
		"vod_play_url":  playURL,
		"vod_play_from": v.PlayFrom,
		"vod_remarks":   v.Remark,
		"vod_content":   v.Content,
	}
}

func cmsList(videos []store.Video, host string) []map[string]any {
	out := make([]map[string]any, 0, len(videos))
	for _, v := range videos {
		out = append(out, vodToCms(v, host))
	}
	return out
}

// ---------- admin handlers ----------

func (a *api) handleCreatePlan(w http.ResponseWriter, r *http.Request) {
	var p store.Plan
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if p.ID == "" || p.Name == "" || p.DurationDays <= 0 {
		writeError(w, http.StatusBadRequest, "id、name、duration_days 为必填，duration_days 需大于 0")
		return
	}
	if p.MaxDevices <= 0 {
		p.MaxDevices = 1
	}
	if err := a.store.CreatePlan(p); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "plan": p})
}

func (a *api) handleListPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := a.store.ListPlans()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans})
}

func (a *api) handleDeletePlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.requireDeletePassword(w, r) {
		return
	}
	if err := a.store.DeletePlan(id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleGenerateCodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PlanID  string `json:"plan_id"`
		Count   int    `json:"count"`
		BatchID string `json:"batch_id"`
		Prefix  string `json:"prefix"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	codes, err := a.store.GenerateCodes(req.PlanID, req.Count, req.BatchID, req.Prefix)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(codes), "codes": codes})
}

func (a *api) handleListCodes(w http.ResponseWriter, r *http.Request) {
	batch := r.URL.Query().Get("batch_id")
	codes, err := a.store.ListCodes(batch, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"codes": codes})
}

func (a *api) handleDeleteCode(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !a.requireDeletePassword(w, r) {
		return
	}
	if err := a.store.DeleteCode(code); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleBulkDeleteCodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Codes          []string `json:"codes"`
		DeletePassword string   `json:"delete_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if !a.checkDeletePassword(w, req.DeletePassword) {
		return
	}
	if len(req.Codes) == 0 {
		writeError(w, http.StatusBadRequest, "请选择要删除的卡密")
		return
	}
	deleted := make([]string, 0, len(req.Codes))
	failures := make([]string, 0)
	for _, code := range req.Codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if err := a.store.DeleteCode(code); err != nil {
			failures = append(failures, code+": "+err.Error())
		} else {
			deleted = append(deleted, code)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            len(failures) == 0,
		"deleted_count": len(deleted),
		"deleted":       deleted,
		"errors":        failures,
	})
}

func (a *api) handleUpdateCodePlan(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req struct {
		PlanID string `json:"plan_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if err := a.store.UpdateCodePlan(code, req.PlanID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleBanDevice(ban bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		status := "active"
		if ban {
			status = "banned"
		}
		if err := a.store.SetDeviceStatus(id, status); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "device_id": id, "status": status})
	}
}

func (a *api) handleExtendDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Days int `json:"days"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	newExpire, err := a.store.ExtendSubscription(id, req.Days)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "device_id": id, "expire_at": newExpire})
}

func (a *api) handleSetDeviceLiveSource(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		LiveSourceID  string   `json:"live_source_id"`
		LiveSourceIDs []string `json:"live_source_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	ids := req.LiveSourceIDs
	if len(ids) == 0 && strings.TrimSpace(req.LiveSourceID) != "" {
		ids = []string{strings.TrimSpace(req.LiveSourceID)}
	}
	if err := a.store.SetDeviceLiveSources(id, ids); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "device_id": id, "live_source_ids": ids})
}

func (a *api) handleSetDevicePlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		PlanID string `json:"plan_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	planID := strings.TrimSpace(req.PlanID)
	if planID == "" {
		writeError(w, http.StatusBadRequest, "请选择套餐")
		return
	}
	if err := a.store.SetDevicePlan(id, planID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "device_id": id, "plan_id": planID})
}

func (a *api) handleSetDeviceRebind(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Allow bool `json:"allow"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if err := a.store.SetDeviceRebind(id, req.Allow); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "device_id": id, "allow_rebind": req.Allow})
}

func (a *api) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.requireDeletePassword(w, r) {
		return
	}
	if err := a.store.DeleteDevice(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleBulkDeleteDevices(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceIDs      []string `json:"device_ids"`
		DeletePassword string   `json:"delete_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if !a.checkDeletePassword(w, req.DeletePassword) {
		return
	}
	if len(req.DeviceIDs) == 0 {
		writeError(w, http.StatusBadRequest, "请选择要删除的设备")
		return
	}
	deleted := make([]string, 0, len(req.DeviceIDs))
	failures := make([]string, 0)
	for _, deviceID := range req.DeviceIDs {
		deviceID = strings.TrimSpace(deviceID)
		if deviceID == "" {
			continue
		}
		if err := a.store.DeleteDevice(deviceID); err != nil {
			failures = append(failures, deviceID+": "+err.Error())
		} else {
			deleted = append(deleted, deviceID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            len(failures) == 0,
		"deleted_count": len(deleted),
		"deleted":       deleted,
		"errors":        failures,
	})
}

func (a *api) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	dp, _ := a.store.GetSetting("delete_password")
	ap, _ := a.store.GetSetting("admin_password")
	qq, _ := a.store.GetSetting("contact_qq")
	tg, _ := a.store.GetSetting("contact_tg")
	wechat, _ := a.store.GetSetting("contact_wechat")
	sqq, _ := a.store.GetSetting("startup_contact_qq")
	stg, _ := a.store.GetSetting("startup_contact_tg")
	swechat, _ := a.store.GetSetting("startup_contact_wechat")
	copyright, _ := a.store.GetSetting("site_copyright")
	icpNumber, _ := a.store.GetSetting("site_icp_number")
	icpURL, _ := a.store.GetSetting("site_icp_url")
	policeNumber, _ := a.store.GetSetting("site_police_number")
	policeURL, _ := a.store.GetSetting("site_police_url")
	homeEnabled, _ := a.store.GetSetting("site_home_enabled")
	totpEnabled, _ := a.store.GetSetting("totp_enabled")
	if sqq == "" {
		sqq = qq
	}
	if stg == "" {
		stg = tg
	}
	if swechat == "" {
		swechat = wechat
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"delete_password_set":    dp != "",
		"admin_password_set":     ap != "",
		"contact_qq":             qq,
		"contact_tg":             tg,
		"contact_wechat":         wechat,
		"startup_contact_qq":     sqq,
		"startup_contact_tg":     stg,
		"startup_contact_wechat": swechat,
		"site_copyright":         copyright,
		"site_icp_number":        icpNumber,
		"site_icp_url":           icpURL,
		"site_police_number":     policeNumber,
		"site_police_url":        policeURL,
		"home_enabled":           homeEnabled != "0",
		"totp_enabled":           totpEnabled == "1",
	})
}

func (a *api) handleSetContacts(w http.ResponseWriter, r *http.Request) {
	var req struct {
		QQ     string `json:"qq"`
		TG     string `json:"tg"`
		WeChat string `json:"wechat"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	for key, value := range map[string]string{
		"contact_qq":     strings.TrimSpace(req.QQ),
		"contact_tg":     strings.TrimSpace(req.TG),
		"contact_wechat": strings.TrimSpace(req.WeChat),
	} {
		if err := a.store.SetSetting(key, value); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleSetStartupContacts(w http.ResponseWriter, r *http.Request) {
	var req struct {
		QQ     string `json:"qq"`
		TG     string `json:"tg"`
		WeChat string `json:"wechat"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	for key, value := range map[string]string{
		"startup_contact_qq":     strings.TrimSpace(req.QQ),
		"startup_contact_tg":     strings.TrimSpace(req.TG),
		"startup_contact_wechat": strings.TrimSpace(req.WeChat),
		"contact_qq":             strings.TrimSpace(req.QQ),
		"contact_tg":             strings.TrimSpace(req.TG),
		"contact_wechat":         strings.TrimSpace(req.WeChat),
	} {
		if err := a.store.SetSetting(key, value); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleSetSiteInfo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Copyright    string `json:"copyright"`
		ICPNumber    string `json:"icp_number"`
		ICPURL       string `json:"icp_url"`
		PoliceNumber string `json:"police_number"`
		PoliceURL    string `json:"police_url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	for key, value := range map[string]string{
		"site_copyright":     strings.TrimSpace(req.Copyright),
		"site_icp_number":    strings.TrimSpace(req.ICPNumber),
		"site_icp_url":       strings.TrimSpace(req.ICPURL),
		"site_police_number": strings.TrimSpace(req.PoliceNumber),
		"site_police_url":    strings.TrimSpace(req.PoliceURL),
	} {
		if err := a.store.SetSetting(key, value); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleSetHomeEnabled(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	value := "0"
	if req.Enabled {
		value = "1"
	}
	if err := a.store.SetSetting("site_home_enabled", value); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": req.Enabled})
}

func (a *api) requireTOTP(w http.ResponseWriter, code string) bool {
	enabled, _ := a.store.GetSetting("totp_enabled")
	if enabled != "1" {
		writeError(w, http.StatusBadRequest, "请先在设置中启用谷歌验证器")
		return false
	}
	secret, _ := a.store.GetSetting("totp_secret")
	if secret == "" || !verifyTOTP(secret, code) {
		writeError(w, http.StatusForbidden, "谷歌验证码错误")
		return false
	}
	return true
}

func (a *api) requireDeletePassword(w http.ResponseWriter, r *http.Request) bool {
	var req struct {
		DeletePassword string `json:"delete_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请输入删除密码")
		return false
	}
	return a.checkDeletePassword(w, req.DeletePassword)
}

func (a *api) checkDeletePassword(w http.ResponseWriter, password string) bool {
	stored, _ := a.store.GetSetting("delete_password")
	if stored == "" {
		writeError(w, http.StatusBadRequest, "请先在设置中配置删除密码")
		return false
	}
	if password != stored {
		writeError(w, http.StatusForbidden, "删除密码错误")
		return false
	}
	return true
}

func (a *api) handleGetTOTPStatus(w http.ResponseWriter, r *http.Request) {
	enabled, _ := a.store.GetSetting("totp_enabled")
	writeJSON(w, http.StatusOK, map[string]any{"enabled": enabled == "1"})
}

func (a *api) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	enabled, _ := a.store.GetSetting("totp_enabled")
	if enabled == "1" {
		writeError(w, http.StatusBadRequest, "谷歌验证器已启用")
		return
	}
	secret, err := newTOTPSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.store.SetSetting("totp_secret", secret); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := a.store.SetSetting("totp_enabled", "0"); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":  secret,
		"otpauth": totpProvisioningURL(secret),
	})
}

func (a *api) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	secret, _ := a.store.GetSetting("totp_secret")
	if secret == "" || !verifyTOTP(secret, req.Code) {
		writeError(w, http.StatusForbidden, "谷歌验证码错误")
		return
	}
	if err := a.store.SetSetting("totp_enabled", "1"); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if !a.requireTOTP(w, req.Code) {
		return
	}
	if err := a.store.SetSetting("totp_enabled", "0"); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleSetDeletePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "删除密码不能为空")
		return
	}
	if existing, _ := a.store.GetSetting("delete_password"); existing != "" {
		if !a.requireTOTP(w, req.Code) {
			return
		}
	}
	if err := a.store.SetSetting("delete_password", req.Password); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleSetAdminPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
		Code        string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if !a.requireTOTP(w, req.Code) {
		return
	}
	cur := a.adminPass
	if dbPass, err := a.store.GetSetting("admin_password"); err == nil && dbPass != "" {
		cur = dbPass
	}
	if req.OldPassword != cur {
		writeError(w, http.StatusForbidden, "旧密码错误")
		return
	}
	if len(req.NewPassword) < 6 {
		writeError(w, http.StatusBadRequest, "新密码至少 6 位")
		return
	}
	if err := a.store.SetSetting("admin_password", req.NewPassword); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleListDevices(w http.ResponseWriter, r *http.Request) {
	field := r.URL.Query().Get("field")
	keyword := strings.TrimSpace(r.URL.Query().Get("q"))
	var devices []store.Device
	var err error
	if keyword == "" {
		devices, err = a.store.ListDevices()
	} else {
		if field == "" {
			field = "code"
		}
		if field != "code" && field != "device" && field != "phone" {
			writeError(w, http.StatusBadRequest, "搜索字段只能是 code、device 或 phone")
			return
		}
		devices, err = a.store.SearchDevices(field, keyword)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (a *api) handleCreateSite(w http.ResponseWriter, r *http.Request) {
	var s store.Site
	if err := decodeJSON(r, &s); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if s.ID == "" || s.Name == "" || s.Group == "" || s.Config == "" {
		writeError(w, http.StatusBadRequest, "id、name、group、config 为必填")
		return
	}
	if !json.Valid([]byte(s.Config)) {
		writeError(w, http.StatusBadRequest, "config 不是合法 JSON")
		return
	}
	if err := a.store.CreateSite(s); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "site": s})
}

func (a *api) handleListSites(w http.ResponseWriter, r *http.Request) {
	sites, err := a.store.ListSites()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": sites})
}

func (a *api) handleListVideos(w http.ResponseWriter, r *http.Request) {
	videos, err := a.store.ListVideos()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"videos": videos})
}

func (a *api) handleCreateVideo(w http.ResponseWriter, r *http.Request) {
	var v store.Video
	if err := decodeJSON(r, &v); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if v.ID == "" || v.Title == "" || v.PlayURL == "" {
		writeError(w, http.StatusBadRequest, "id、title、play_url 为必填")
		return
	}
	if v.PlayFrom == "" {
		v.PlayFrom = "自制"
	}
	if v.Group == "" {
		v.Group = "basic"
	}
	if err := a.store.CreateVideo(v); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "video": v})
}

func (a *api) handleDeleteVideo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.requireDeletePassword(w, r) {
		return
	}
	if err := a.store.DeleteVideo(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleSetVideoEnabled(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if err := a.store.SetVideoEnabled(id, req.Enabled); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": req.Enabled})
}

func (a *api) handleListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := a.store.ListCategories()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": categories})
}

func (a *api) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var c store.Category
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if c.ID == "" || c.Name == "" {
		writeError(w, http.StatusBadRequest, "id、name 为必填")
		return
	}
	if err := a.store.CreateCategory(c); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "category": c})
}

func (a *api) handleDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.requireDeletePassword(w, r) {
		return
	}
	if err := a.store.DeleteCategory(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleSetCategoryEnabled(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if err := a.store.SetCategoryEnabled(id, req.Enabled); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": req.Enabled})
}

func (a *api) handleListLiveSources(w http.ResponseWriter, r *http.Request) {
	lives, err := a.store.ListLiveSources()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"lives": lives})
}

func (a *api) handleCreateLiveSource(w http.ResponseWriter, r *http.Request) {
	var ls store.LiveSource
	if err := decodeJSON(r, &ls); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if ls.ID == "" || ls.Name == "" || ls.URL == "" {
		writeError(w, http.StatusBadRequest, "id、name、url 为必填")
		return
	}
	if err := a.store.CreateLiveSource(ls); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "live": ls})
}

func (a *api) handleSetLiveSourceEnabled(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if err := a.store.SetLiveSourceEnabled(id, req.Enabled); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": req.Enabled})
}

func (a *api) handleListLiveImages(w http.ResponseWriter, r *http.Request) {
	type imageItem struct {
		Name      string `json:"name"`
		URL       string `json:"url"`
		UpdatedAt int64  `json:"updated_at"`
	}
	dir := filepath.Join(a.uploadDir, "live-images")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}
	images := make([]imageItem, 0)
	base := baseURL(r)
	for _, entry := range entries {
		if entry.IsDir() || !allowed[strings.ToLower(filepath.Ext(entry.Name()))] {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		images = append(images, imageItem{
			Name:      entry.Name(),
			URL:       base + "/live-images/" + url.PathEscape(entry.Name()),
			UpdatedAt: info.ModTime().Unix(),
		})
	}
	sort.Slice(images, func(i, j int) bool {
		return images[i].UpdatedAt > images[j].UpdatedAt
	})
	writeJSON(w, http.StatusOK, map[string]any{"images": images})
}

func (a *api) handleUploadLiveImage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "上传失败，图片不能超过 10MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "缺少图片文件")
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}
	if !allowed[ext] {
		writeError(w, http.StatusBadRequest, "只支持 jpg、jpeg、png、webp、gif 图片")
		return
	}
	dir := filepath.Join(a.uploadDir, "live-images")
	if err := os.MkdirAll(dir, 0755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	token, err := newSessionToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	name := token + ext
	dst := filepath.Join(dir, name)
	out, err := os.Create(dst)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := io.Copy(out, file); err != nil {
		out.Close()
		_ = os.Remove(dst)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out.Close()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":  true,
		"url": baseURL(r) + "/live-images/" + name,
	})
}

func (a *api) handleLiveImage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" || name != filepath.Base(name) {
		writeError(w, http.StatusNotFound, "图片不存在")
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}
	if !allowed[ext] {
		writeError(w, http.StatusNotFound, "图片不存在")
		return
	}
	path := filepath.Join(a.uploadDir, "live-images", name)
	if _, err := os.Stat(path); err != nil {
		writeError(w, http.StatusNotFound, "图片不存在")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, path)
}

func (a *api) handleDeleteLiveSource(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.requireDeletePassword(w, r) {
		return
	}
	if err := a.store.DeleteLiveSource(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *api) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := a.store.Stats()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// ---------- middleware / helpers ----------

func (a *api) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" || !a.validSession(token) {
			writeError(w, http.StatusUnauthorized, "未登录或登录已过期")
			return
		}
		next(w, r)
	}
}

func (a *api) validSession(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	expire, ok := a.sessions[token]
	if !ok {
		return false
	}
	if expire < time.Now().Unix() {
		delete(a.sessions, token)
		return false
	}
	return true
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return ""
}

func newSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[req] %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrCodeNotFound),
		errors.Is(err, store.ErrCodeUsed),
		errors.Is(err, store.ErrCodeDisabled),
		errors.Is(err, store.ErrPlanDisabled),
		errors.Is(err, store.ErrDeviceBanned),
		errors.Is(err, store.ErrPhoneMismatch),
		errors.Is(err, store.ErrDevicePhoneBound),
		errors.Is(err, store.ErrRebindDisabled):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, store.ErrPhoneRequired),
		errors.Is(err, store.ErrPhoneInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrTokenInvalid):
		writeError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, store.ErrSubExpired):
		writeError(w, http.StatusForbidden, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

// ---------- app version ----------

func (a *api) handleGetAppVersion(w http.ResponseWriter, r *http.Request) {
	v, err := a.store.GetAppVersion()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if v == nil {
		v = &store.AppVersion{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": v})
}

func (a *api) handleSetAppVersion(w http.ResponseWriter, r *http.Request) {
	var v store.AppVersion
	if err := decodeJSON(r, &v); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if v.VersionCode <= 0 || strings.TrimSpace(v.VersionName) == "" {
		writeError(w, http.StatusBadRequest, "version_code 和 version_name 为必填")
		return
	}
	if strings.TrimSpace(v.URL) == "" {
		if old, _ := a.store.GetAppVersion(); old != nil {
			v.URL = old.URL
		}
	}
	if strings.TrimSpace(v.URL) == "" {
		writeError(w, http.StatusBadRequest, "请先上传 APK 或填写下载地址")
		return
	}
	if err := a.store.SetAppVersion(v); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": v})
}

func (a *api) handleUploadApp(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "上传失败: "+err.Error())
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "缺少 APK 文件")
		return
	}
	defer file.Close()
	if err := os.MkdirAll(a.uploadDir, 0755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	code, _ := strconv.ParseInt(r.FormValue("version_code"), 10, 64)
	name := strings.TrimSpace(r.FormValue("version_name"))
	if code <= 0 || name == "" {
		writeError(w, http.StatusBadRequest, "请填写 version_code 和 version_name 后再上传")
		return
	}
	safeName := apkFileName(name, code)
	dst := filepath.Join(a.uploadDir, safeName)
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err = io.Copy(out, file); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out.Close()
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	v := store.AppVersion{
		VersionCode: code,
		VersionName: name,
		URL:         baseURL(r) + "/download/" + url.PathEscape(safeName),
		Changelog:   r.FormValue("changelog"),
		ForceUpdate: r.FormValue("force_update") == "true",
		Enabled:     r.FormValue("enabled") != "false",
	}
	if err := a.store.SetAppVersion(v); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": v})
}

func apkFileName(versionName string, code int64) string {
	var safe strings.Builder
	for _, r := range versionName {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '.' || r == '-' || r == '_' {
			safe.WriteRune(r)
		}
	}
	base := strings.Trim(safe.String(), "._-")
	if base == "" {
		base = strconv.FormatInt(code, 10)
	}
	return "IPTV-" + base + ".apk"
}

func (a *api) handleVersionCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	current, _ := strconv.ParseInt(r.URL.Query().Get("version_code"), 10, 64)
	v, err := a.store.GetAppVersion()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if v == nil {
		writeJSON(w, http.StatusOK, map[string]any{"has_update": false})
		return
	}
	hasUpdate := v.Enabled && strings.TrimSpace(v.URL) != "" && v.VersionCode > current
	writeJSON(w, http.StatusOK, map[string]any{
		"has_update":   hasUpdate,
		"version_code": v.VersionCode,
		"version_name": v.VersionName,
		"url":          v.URL,
		"changelog":    v.Changelog,
		"force_update": v.ForceUpdate,
	})
}

func (a *api) handleDownloadFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" || name != filepath.Base(name) || !strings.HasSuffix(strings.ToLower(name), ".apk") {
		writeError(w, http.StatusNotFound, "APK 不存在")
		return
	}
	path := filepath.Join(a.uploadDir, name)
	if _, err := os.Stat(path); err != nil {
		writeError(w, http.StatusNotFound, "APK 不存在")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	http.ServeFile(w, r, path)
}

func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if xf := r.Header.Get("X-Forwarded-Proto"); xf != "" {
		scheme = xf
	}
	return scheme + "://" + r.Host
}
