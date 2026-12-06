package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrCodeNotFound     = errors.New("卡密不存在")
	ErrCodeUsed         = errors.New("卡密已经使用，如需换绑请联系管理员")
	ErrCodeDisabled     = errors.New("卡密已被禁用")
	ErrPlanDisabled     = errors.New("套餐已下架")
	ErrDeviceBanned     = errors.New("设备已被封禁")
	ErrTokenInvalid     = errors.New("订阅凭证无效")
	ErrSubExpired       = errors.New("订阅已到期")
	ErrPhoneRequired    = errors.New("请输入手机号")
	ErrPhoneInvalid     = errors.New("请输入正确的手机号")
	ErrPhoneMismatch    = errors.New("卡密绑定的手机号不一致")
	ErrDevicePhoneBound = errors.New("该设备已绑定其他手机号")
	ErrRebindDisabled   = errors.New("如需换绑请联系管理员")
)

type Plan struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	PriceCents   int      `json:"price_cents"`
	DurationDays int      `json:"duration_days"`
	MaxDevices   int      `json:"max_devices"`
	SiteGroups   []string `json:"site_groups"`
	Enabled      bool     `json:"enabled"`
}

type Device struct {
	DeviceID        string   `json:"device_id"`
	Status          string   `json:"status"`
	CreatedAt       int64    `json:"created_at"`
	PlanID          string   `json:"plan_id,omitempty"`
	PlanName        string   `json:"plan_name,omitempty"`
	ExpireAt        int64    `json:"expire_at,omitempty"`
	LastCode        string   `json:"last_code,omitempty"`
	Phone           string   `json:"phone,omitempty"`
	AllowRebind     bool     `json:"allow_rebind"`
	LiveSourceID    string   `json:"live_source_id,omitempty"`
	LiveSourceName  string   `json:"live_source_name,omitempty"`
	LiveSourceIDs   []string `json:"live_source_ids"`
	LiveSourceNames []string `json:"live_source_names"`
}

type Subscription struct {
	DeviceID string `json:"device_id"`
	PlanID   string `json:"plan_id"`
	PlanName string `json:"plan_name"`
	ExpireAt int64  `json:"expire_at"`
}

type ActivationCode struct {
	Code        string `json:"code"`
	PlanID      string `json:"plan_id"`
	BatchID     string `json:"batch_id"`
	Status      string `json:"status"`
	DeviceID    string `json:"device_id,omitempty"`
	Phone       string `json:"phone,omitempty"`
	ActivatedAt int64  `json:"activated_at,omitempty"`
	CreatedAt   int64  `json:"created_at"`
}

type Site struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Config  string `json:"config"`
	Enabled bool   `json:"enabled"`
}

type Video struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Cover    string `json:"cover"`
	Category string `json:"category"`
	PlayURL  string `json:"play_url"`
	PlayFrom string `json:"play_from"`
	Remark   string `json:"remark"`
	Content  string `json:"content"`
	Group    string `json:"group"`
	FilePath string `json:"file_path"`
	Enabled  bool   `json:"enabled"`
}

type Category struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Sort    int    `json:"sort"`
	Access  string `json:"access"`
	Enabled bool   `json:"enabled"`
}

type LiveSource struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Pic     string `json:"pic"`
	Sort    int    `json:"sort"`
	Enabled bool   `json:"enabled"`
}

type AppVersion struct {
	VersionCode int64  `json:"version_code"`
	VersionName string `json:"version_name"`
	URL         string `json:"url"`
	Changelog   string `json:"changelog"`
	ForceUpdate bool   `json:"force_update"`
	Enabled     bool   `json:"enabled"`
	UpdatedAt   int64  `json:"updated_at"`
}

type Stats struct {
	TotalDevices int `json:"total_devices"`
	ActiveSubs   int `json:"active_subscriptions"`
	ExpiringSoon int `json:"expiring_soon"`
	CodesUnused  int `json:"codes_unused"`
	CodesUsed    int `json:"codes_used"`
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	journalMode := strings.ToUpper(strings.TrimSpace(os.Getenv("SUB_SQLITE_JOURNAL")))
	switch journalMode {
	case "":
		journalMode = "DELETE"
	case "DELETE", "TRUNCATE", "PERSIST", "WAL":
	default:
		return nil, fmt.Errorf("invalid SUB_SQLITE_JOURNAL %q", journalMode)
	}
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(" + journalMode + ")"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA journal_mode=` + journalMode + `;`); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) GetSetting(key string) (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO settings (key,value) VALUES (?,?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		key, value,
	)
	return err
}

func (s *Store) EnsureAdminPassword(defaultPass string) error {
	cur, err := s.GetSetting("admin_password")
	if err != nil {
		return err
	}
	if cur == "" {
		return s.SetSetting("admin_password", defaultPass)
	}
	return nil
}

func migrate(db *sql.DB) error {
	schema := `
CREATE TABLE IF NOT EXISTS plans (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  price_cents INTEGER NOT NULL DEFAULT 0,
  duration_days INTEGER NOT NULL,
  max_devices INTEGER NOT NULL DEFAULT 1,
  site_groups TEXT NOT NULL DEFAULT '[]',
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS devices (
  device_id TEXT PRIMARY KEY,
  status TEXT NOT NULL DEFAULT 'active',
  phone TEXT NOT NULL DEFAULT '',
  allow_rebind INTEGER NOT NULL DEFAULT 0,
  live_source_id TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS subscriptions (
  device_id TEXT PRIMARY KEY,
  plan_id TEXT NOT NULL,
  expire_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS activation_codes (
  code TEXT PRIMARY KEY,
  plan_id TEXT NOT NULL,
  batch_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'unused',
  device_id TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  activated_at INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS tokens (
  token TEXT PRIMARY KEY,
  device_id TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  revoked INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_tokens_device ON tokens(device_id);
CREATE TABLE IF NOT EXISTS sites (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  grp TEXT NOT NULL,
  config TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS videos (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  cover TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT '',
  play_url TEXT NOT NULL,
  play_from TEXT NOT NULL DEFAULT '自制',
  remark TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  grp TEXT NOT NULL DEFAULT 'basic',
  file_path TEXT NOT NULL DEFAULT '',
  enabled INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS categories (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  sort INTEGER NOT NULL DEFAULT 0,
  access TEXT NOT NULL DEFAULT 'free',
  enabled INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS live_sources (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  url TEXT NOT NULL,
  pic TEXT NOT NULL DEFAULT '',
  sort INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS device_live_sources (
  device_id TEXT NOT NULL,
  live_source_id TEXT NOT NULL,
  PRIMARY KEY (device_id, live_source_id)
);
CREATE INDEX IF NOT EXISTS idx_device_live_sources_device ON device_live_sources(device_id);
CREATE TABLE IF NOT EXISTS app_versions (
  id INTEGER PRIMARY KEY,
  version_code INTEGER NOT NULL DEFAULT 0,
  version_name TEXT NOT NULL DEFAULT '',
  url TEXT NOT NULL DEFAULT '',
  changelog TEXT NOT NULL DEFAULT '',
  force_update INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);
`
	_, err := db.Exec(schema)
	if err == nil {
		// 兼容旧表：补充 file_path 字段
		_, _ = db.Exec(`ALTER TABLE videos ADD COLUMN file_path TEXT NOT NULL DEFAULT ''`)
		// 兼容旧表：补充设备绑定的直播源
		_, _ = db.Exec(`ALTER TABLE devices ADD COLUMN live_source_id TEXT NOT NULL DEFAULT ''`)
		// 兼容旧表：分类访问级别，free=非会员，member=会员
		_, _ = db.Exec(`ALTER TABLE categories ADD COLUMN access TEXT NOT NULL DEFAULT 'free'`)
		// 兼容旧表：设备/卡密绑定手机号
		_, _ = db.Exec(`ALTER TABLE devices ADD COLUMN phone TEXT NOT NULL DEFAULT ''`)
		_, _ = db.Exec(`ALTER TABLE activation_codes ADD COLUMN phone TEXT NOT NULL DEFAULT ''`)
		_, _ = db.Exec(`ALTER TABLE devices ADD COLUMN allow_rebind INTEGER NOT NULL DEFAULT 0`)
		// 兼容旧数据：把单一直播源绑定迁移到多源表
		_, _ = db.Exec(`INSERT OR IGNORE INTO device_live_sources (device_id, live_source_id)
			SELECT device_id, live_source_id FROM devices WHERE live_source_id <> ''`)
		// 兼容旧表：直播源图片
		_, _ = db.Exec(`ALTER TABLE live_sources ADD COLUMN pic TEXT NOT NULL DEFAULT ''`)
		// 修正历史数据：已使用卡密改过套餐但设备订阅未同步的情况（只执行一次）
		var planSyncDone int
		_ = db.QueryRow(`SELECT COUNT(*) FROM settings WHERE key='migration_plan_sync_v1'`).Scan(&planSyncDone)
		if planSyncDone == 0 {
			_, _ = db.Exec(`UPDATE subscriptions
				SET plan_id = (
					SELECT c.plan_id FROM activation_codes c
					WHERE c.device_id = subscriptions.device_id AND c.status='used'
					ORDER BY c.activated_at DESC LIMIT 1
				)
				WHERE EXISTS (
					SELECT 1 FROM activation_codes c
					WHERE c.device_id = subscriptions.device_id AND c.status='used'
				)`)
			_, _ = db.Exec(`INSERT OR IGNORE INTO settings (key,value) VALUES ('migration_plan_sync_v1','1')`)
		}
	}
	return err
}

func (s *Store) SeedDemo() error {
	now := time.Now().Unix()
	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM plans`).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		if _, err := s.db.Exec(
			`INSERT OR IGNORE INTO plans (id,name,price_cents,duration_days,max_devices,site_groups,enabled,created_at) VALUES
			 ('free','免费版',0,36500,1,'["basic"]',1,?),
			 ('vip_month','VIP月卡',990,30,1,'["basic","premium"]',1,?)`,
			now, now,
		); err != nil {
			return err
		}
	}
	selfmadeConfig := `{"sites":[{"key":"selfmade","name":"自制片库","type":1,"api":"__HOST__/cms/vod","searchable":1,"quickSearch":1,"filterable":0}]}`
	_, err := s.db.Exec(
		`INSERT INTO sites (id,name,grp,config,enabled) VALUES ('selfmade','自制片库','basic',?,1)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name, grp=excluded.grp, config=excluded.config, enabled=excluded.enabled`,
		selfmadeConfig,
	)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT OR IGNORE INTO categories (id,name,sort,enabled) VALUES ('jiaocheng','教程',0,1)`,
	)
	return err
}

// ---------- plans ----------

func (s *Store) CreatePlan(p Plan) error {
	groups, err := json.Marshal(p.SiteGroups)
	if err != nil {
		return err
	}
	enabled := 0
	if p.Enabled {
		enabled = 1
	}
	_, err = s.db.Exec(
		`INSERT INTO plans (id,name,price_cents,duration_days,max_devices,site_groups,enabled,created_at)
		 VALUES (?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name, price_cents=excluded.price_cents,
		 duration_days=excluded.duration_days, max_devices=excluded.max_devices,
		 site_groups=excluded.site_groups, enabled=excluded.enabled`,
		p.ID, p.Name, p.PriceCents, p.DurationDays, p.MaxDevices, string(groups), enabled, time.Now().Unix(),
	)
	return err
}

func (s *Store) GetPlan(id string) (*Plan, error) {
	var p Plan
	var groups string
	var enabled int
	err := s.db.QueryRow(
		`SELECT id,name,price_cents,duration_days,max_devices,site_groups,enabled FROM plans WHERE id=?`,
		id,
	).Scan(&p.ID, &p.Name, &p.PriceCents, &p.DurationDays, &p.MaxDevices, &groups, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("套餐不存在: %s", id)
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(groups), &p.SiteGroups)
	p.Enabled = enabled == 1
	return &p, nil
}

func (s *Store) DeletePlan(id string) error {
	if id == "free" {
		return errors.New("免费版是默认套餐，不能删除")
	}
	var codeCount, subCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM activation_codes WHERE plan_id=?`, id).Scan(&codeCount); err != nil {
		return err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM subscriptions WHERE plan_id=?`, id).Scan(&subCount); err != nil {
		return err
	}
	if codeCount > 0 || subCount > 0 {
		return fmt.Errorf("该套餐正在使用中（卡密 %d 个，设备 %d 台），请先修改相关套餐", codeCount, subCount)
	}
	res, err := s.db.Exec(`DELETE FROM plans WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("套餐不存在: %s", id)
	}
	return nil
}

func (s *Store) ListPlans() ([]Plan, error) {
	rows, err := s.db.Query(
		`SELECT id,name,price_cents,duration_days,max_devices,site_groups,enabled FROM plans ORDER BY price_cents ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Plan, 0)
	for rows.Next() {
		var p Plan
		var groups string
		var enabled int
		if err := rows.Scan(&p.ID, &p.Name, &p.PriceCents, &p.DurationDays, &p.MaxDevices, &groups, &enabled); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(groups), &p.SiteGroups)
		p.Enabled = enabled == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

// ---------- codes ----------

func (s *Store) GenerateCodes(planID string, count int, batchID, prefix string) ([]string, error) {
	if count <= 0 || count > 10000 {
		return nil, errors.New("数量必须在 1 到 10000 之间")
	}
	if _, err := s.GetPlan(planID); err != nil {
		return nil, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(
		`INSERT INTO activation_codes (code,plan_id,batch_id,status,created_at) VALUES (?,?,?,'unused',?)`,
	)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	var codes []string
	for i := 0; i < count; i++ {
		code := prefix + randomCode(16)
		if _, err := stmt.Exec(code, planID, batchID, time.Now().Unix()); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return codes, nil
}

func (s *Store) ListCodes(batchID string, limit int) ([]ActivationCode, error) {
	q := `SELECT code,plan_id,batch_id,status,device_id,phone,activated_at,created_at FROM activation_codes`
	var args []any
	if batchID != "" {
		q += ` WHERE batch_id=?`
		args = append(args, batchID)
	}
	q += ` ORDER BY created_at DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ActivationCode, 0)
	for rows.Next() {
		var c ActivationCode
		if err := rows.Scan(&c.Code, &c.PlanID, &c.BatchID, &c.Status, &c.DeviceID, &c.Phone, &c.ActivatedAt, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) UpdateCodePlan(code, planID string) error {
	plan, err := s.GetPlan(planID)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var deviceID, status string
	err = tx.QueryRow(`SELECT device_id,status FROM activation_codes WHERE code=?`, code).Scan(&deviceID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("卡密不存在: %s", code)
	}
	if err != nil {
		return err
	}
	res, err := tx.Exec(`UPDATE activation_codes SET plan_id=? WHERE code=?`, planID, code)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("卡密不存在: %s", code)
	}
	// 已使用的卡密：同步设备当前订阅套餐，保留原到期时间。
	if status == "used" && deviceID != "" {
		now := time.Now().Unix()
		var cnt int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM subscriptions WHERE device_id=?`, deviceID).Scan(&cnt); err != nil {
			return err
		}
		if cnt == 0 {
			expireAt := now + int64(plan.DurationDays)*86400
			if _, err := tx.Exec(
				`INSERT INTO subscriptions (device_id,plan_id,expire_at,updated_at) VALUES (?,?,?,?)`,
				deviceID, planID, expireAt, now,
			); err != nil {
				return err
			}
		} else if _, err := tx.Exec(
			`UPDATE subscriptions SET plan_id=?, updated_at=? WHERE device_id=?`,
			planID, now, deviceID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteCode(code string) error {
	var deviceID, status string
	err := s.db.QueryRow(`SELECT device_id,status FROM activation_codes WHERE code=?`, code).Scan(&deviceID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("卡密不存在: %s", code)
	}
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM activation_codes WHERE code=?`, code); err != nil {
		return err
	}
	if status == "used" && deviceID != "" {
		return s.DeleteDevice(deviceID)
	}
	return nil
}

// ---------- devices & subscriptions ----------

func (s *Store) deviceStatus(deviceID string) (string, error) {
	var status string
	err := s.db.QueryRow(`SELECT status FROM devices WHERE device_id=?`, deviceID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return status, err
}

func (s *Store) DeviceStatus(deviceID string) (string, error) {
	return s.deviceStatus(deviceID)
}

func (s *Store) ListDevices() ([]Device, error) {
	return s.queryDevices("", "")
}

func (s *Store) SearchDevices(field, keyword string) ([]Device, error) {
	return s.queryDevices(field, keyword)
}

func (s *Store) queryDevices(field, keyword string) ([]Device, error) {
	query := `SELECT d.device_id, d.status, d.created_at,
		        s.plan_id, p.name, s.expire_at,
		        (SELECT code FROM activation_codes WHERE device_id=d.device_id AND status='used' ORDER BY activated_at DESC LIMIT 1) AS last_code,
		        d.phone, d.allow_rebind, d.live_source_id, l.name
		 FROM devices d
		 LEFT JOIN subscriptions s ON s.device_id = d.device_id
		 LEFT JOIN plans p ON p.id = s.plan_id
		 LEFT JOIN live_sources l ON l.id = d.live_source_id`
	var args []any
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		switch field {
		case "code":
			query += ` WHERE EXISTS (SELECT 1 FROM activation_codes c WHERE c.device_id=d.device_id AND c.status='used' AND c.code LIKE ?)`
		case "device":
			query += ` WHERE d.device_id LIKE ?`
		case "phone":
			query += ` WHERE d.phone LIKE ?`
		default:
			return nil, errors.New("搜索字段只能是 code、device 或 phone")
		}
		args = append(args, like)
	}
	query += ` ORDER BY d.created_at DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Device, 0)
	for rows.Next() {
		var d Device
		var planID, planName, lastCode, phone, liveSourceID, liveSourceName sql.NullString
		var expireAt sql.NullInt64
		var allowRebind int
		if err := rows.Scan(&d.DeviceID, &d.Status, &d.CreatedAt, &planID, &planName, &expireAt, &lastCode, &phone, &allowRebind, &liveSourceID, &liveSourceName); err != nil {
			return nil, err
		}
		d.PlanID = planID.String
		d.PlanName = planName.String
		d.ExpireAt = expireAt.Int64
		d.LastCode = lastCode.String
		d.Phone = phone.String
		d.AllowRebind = allowRebind == 1
		d.LiveSourceID = liveSourceID.String
		d.LiveSourceName = liveSourceName.String
		out = append(out, d)
	}
	mappingRows, err := s.db.Query(
		`SELECT dls.device_id, l.id, l.name
		 FROM device_live_sources dls JOIN live_sources l ON l.id = dls.live_source_id
		 ORDER BY l.sort ASC, l.name ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer mappingRows.Close()
	mappings := make(map[string][]LiveSource)
	for mappingRows.Next() {
		var deviceID string
		var ls LiveSource
		if err := mappingRows.Scan(&deviceID, &ls.ID, &ls.Name); err != nil {
			return nil, err
		}
		mappings[deviceID] = append(mappings[deviceID], ls)
	}
	if err := mappingRows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		sources := mappings[out[i].DeviceID]
		if len(sources) == 0 {
			continue
		}
		ids := make([]string, 0, len(sources))
		names := make([]string, 0, len(sources))
		for _, source := range sources {
			ids = append(ids, source.ID)
			names = append(names, source.Name)
		}
		out[i].LiveSourceIDs = ids
		out[i].LiveSourceNames = names
		out[i].LiveSourceID = ids[0]
		out[i].LiveSourceName = names[0]
	}
	return out, rows.Err()
}

// SetDeviceLiveSource 兼容旧调用，只绑定一个直播源。
func (s *Store) SetDeviceLiveSource(deviceID, liveSourceID string) error {
	var ids []string
	if strings.TrimSpace(liveSourceID) != "" {
		ids = []string{liveSourceID}
	}
	return s.SetDeviceLiveSources(deviceID, ids)
}

func (s *Store) SetDeviceLiveSources(deviceID string, liveSourceIDs []string) error {
	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE device_id=?`, deviceID).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		return fmt.Errorf("设备不存在: %s", deviceID)
	}
	ids := make([]string, 0, len(liveSourceIDs))
	seen := make(map[string]bool)
	for _, id := range liveSourceIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		var sourceCnt int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM live_sources WHERE id=? AND enabled=1`, id).Scan(&sourceCnt); err != nil {
			return err
		}
		if sourceCnt == 0 {
			return fmt.Errorf("直播源不存在或已停用: %s", id)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM device_live_sources WHERE device_id=?`, deviceID); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`INSERT INTO device_live_sources (device_id, live_source_id) VALUES (?,?)`, deviceID, id); err != nil {
			return err
		}
	}
	primary := ""
	if len(ids) > 0 {
		primary = ids[0]
	}
	if _, err := tx.Exec(`UPDATE devices SET live_source_id=? WHERE device_id=?`, primary, deviceID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListDeviceLiveSources(deviceID string) ([]LiveSource, error) {
	rows, err := s.db.Query(
		`SELECT l.id,l.name,l.url,l.pic,l.sort,l.enabled
		 FROM device_live_sources dls JOIN live_sources l ON l.id = dls.live_source_id
		 WHERE dls.device_id=? ORDER BY l.sort ASC, l.name ASC`,
		deviceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LiveSource, 0)
	for rows.Next() {
		var ls LiveSource
		var enabled int
		if err := rows.Scan(&ls.ID, &ls.Name, &ls.URL, &ls.Pic, &ls.Sort, &enabled); err != nil {
			return nil, err
		}
		ls.Enabled = enabled == 1
		out = append(out, ls)
	}
	return out, rows.Err()
}

// DeviceLiveSource 返回设备绑定的第一个直播源，未绑定返回 nil。
func (s *Store) DeviceLiveSource(deviceID string) (*LiveSource, error) {
	list, err := s.ListDeviceLiveSources(deviceID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func (s *Store) ExtendSubscription(deviceID string, days int) (int64, error) {
	if days <= 0 {
		return 0, errors.New("续期天数必须大于 0")
	}
	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE device_id=?`, deviceID).Scan(&cnt); err != nil {
		return 0, err
	}
	if cnt == 0 {
		return 0, fmt.Errorf("设备不存在: %s", deviceID)
	}
	now := time.Now().Unix()
	var currentExpire int64
	var planID string
	err := s.db.QueryRow(`SELECT plan_id,expire_at FROM subscriptions WHERE device_id=?`, deviceID).Scan(&planID, &currentExpire)
	if errors.Is(err, sql.ErrNoRows) {
		planID = "free"
		currentExpire = 0
	} else if err != nil {
		return 0, err
	}
	base := now
	if currentExpire > base {
		base = currentExpire
	}
	newExpire := base + int64(days)*86400
	if _, err := s.db.Exec(
		`INSERT INTO subscriptions (device_id,plan_id,expire_at,updated_at) VALUES (?,?,?,?)
		 ON CONFLICT(device_id) DO UPDATE SET expire_at=excluded.expire_at, updated_at=excluded.updated_at`,
		deviceID, planID, newExpire, now,
	); err != nil {
		return 0, err
	}
	return newExpire, nil
}

func (s *Store) SetDeviceStatus(deviceID, status string) error {
	res, err := s.db.Exec(`UPDATE devices SET status=? WHERE device_id=?`, status, deviceID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("设备不存在: %s", deviceID)
	}
	if status == "banned" {
		_, _ = s.db.Exec(`UPDATE tokens SET revoked=1 WHERE device_id=?`, deviceID)
	}
	return nil
}

// SetDevicePlan 直接修改设备当前套餐，保留原到期时间；没有订阅时按套餐时长新建。
func (s *Store) SetDevicePlan(deviceID, planID string) error {
	plan, err := s.GetPlan(planID)
	if err != nil {
		return err
	}
	var deviceCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE device_id=?`, deviceID).Scan(&deviceCount); err != nil {
		return err
	}
	if deviceCount == 0 {
		return fmt.Errorf("设备不存在: %s", deviceID)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	var subCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM subscriptions WHERE device_id=?`, deviceID).Scan(&subCount); err != nil {
		return err
	}
	if subCount == 0 {
		expireAt := now + int64(plan.DurationDays)*86400
		if _, err := tx.Exec(
			`INSERT INTO subscriptions (device_id,plan_id,expire_at,updated_at) VALUES (?,?,?,?)`,
			deviceID, planID, expireAt, now,
		); err != nil {
			return err
		}
	} else if _, err := tx.Exec(
		`UPDATE subscriptions SET plan_id=?, updated_at=? WHERE device_id=?`,
		planID, now, deviceID,
	); err != nil {
		return err
	}
	// 设备换套餐时同步绑定卡密的套餐，保持设备与卡密一致。
	if _, err := tx.Exec(
		`UPDATE activation_codes SET plan_id=? WHERE device_id=? AND status='used'`,
		planID, deviceID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetDeviceRebind(deviceID string, allow bool) error {
	value := 0
	if allow {
		value = 1
	}
	res, err := s.db.Exec(`UPDATE devices SET allow_rebind=? WHERE device_id=?`, value, deviceID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("设备不存在: %s", deviceID)
	}
	return nil
}

// ChangeDevicePhone 在管理员开启“允许换绑”后，允许设备更换手机号。
func (s *Store) ChangeDevicePhone(deviceID, rawPhone string) (string, error) {
	phone, err := normalizePhone(rawPhone)
	if err != nil {
		return "", err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var allowRebind int
	err = tx.QueryRow(`SELECT allow_rebind FROM devices WHERE device_id=?`, deviceID).Scan(&allowRebind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("设备不存在: %s", deviceID)
	}
	if err != nil {
		return "", err
	}
	if allowRebind != 1 {
		return "", ErrRebindDisabled
	}
	if _, err := tx.Exec(`UPDATE devices SET phone=?, allow_rebind=0 WHERE device_id=?`, phone, deviceID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`UPDATE activation_codes SET phone=? WHERE device_id=? AND status='used'`, phone, deviceID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return phone, nil
}

func (s *Store) DeleteDevice(deviceID string) error {
	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE device_id=?`, deviceID).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		return fmt.Errorf("设备不存在: %s", deviceID)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM tokens WHERE device_id=?`, deviceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM subscriptions WHERE device_id=?`, deviceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM device_live_sources WHERE device_id=?`, deviceID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM devices WHERE device_id=?`, deviceID); err != nil {
		return err
	}
	// 卡密记录保留，但解绑设备
	if _, err := tx.Exec(`UPDATE activation_codes SET device_id='' WHERE device_id=?`, deviceID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetSubscription(deviceID string) (*Subscription, error) {
	var sub Subscription
	err := s.db.QueryRow(
		`SELECT s.device_id, s.plan_id, p.name, s.expire_at
		 FROM subscriptions s JOIN plans p ON p.id=s.plan_id WHERE s.device_id=?`,
		deviceID,
	).Scan(&sub.DeviceID, &sub.PlanID, &sub.PlanName, &sub.ExpireAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

func (s *Store) DevicePhone(deviceID string) (string, error) {
	var phone string
	err := s.db.QueryRow(`SELECT phone FROM devices WHERE device_id=?`, deviceID).Scan(&phone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return phone, err
}

func normalizePhone(raw string) (string, error) {
	phone := strings.TrimSpace(raw)
	phone = strings.ReplaceAll(phone, " ", "")
	phone = strings.ReplaceAll(phone, "-", "")
	if phone == "" {
		return "", ErrPhoneRequired
	}
	if len(phone) < 6 || len(phone) > 20 {
		return "", ErrPhoneInvalid
	}
	for _, ch := range phone {
		if (ch < '0' || ch > '9') && ch != '+' {
			return "", ErrPhoneInvalid
		}
	}
	return phone, nil
}

func (s *Store) Activate(code, deviceID, rawPhone string) (*Plan, int64, string, error) {
	if deviceID == "" {
		return nil, 0, "", errors.New("设备标识不能为空")
	}
	phone, err := normalizePhone(rawPhone)
	if err != nil {
		return nil, 0, "", err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, 0, "", err
	}
	defer tx.Rollback()

	var planID, status, boundDeviceID, codePhone string
	err = tx.QueryRow(`SELECT plan_id,status,device_id,phone FROM activation_codes WHERE code=?`, code).Scan(&planID, &status, &boundDeviceID, &codePhone)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, "", ErrCodeNotFound
	}
	if err != nil {
		return nil, 0, "", err
	}
	if status == "disabled" {
		return nil, 0, "", ErrCodeDisabled
	}

	plan, err := getPlanTx(tx, planID)
	if err != nil {
		return nil, 0, "", err
	}

	now := time.Now().Unix()
	devStatus, err := deviceStatusTx(tx, deviceID)
	if err != nil {
		return nil, 0, "", err
	}
	if devStatus == "banned" {
		return nil, 0, "", ErrDeviceBanned
	}
	var devicePhone string
	var deviceAllowRebind int
	if devStatus != "" {
		if err := tx.QueryRow(`SELECT phone,allow_rebind FROM devices WHERE device_id=?`, deviceID).Scan(&devicePhone, &deviceAllowRebind); err != nil {
			return nil, 0, "", err
		}
		if devicePhone != "" && devicePhone != phone && deviceAllowRebind != 1 {
			return nil, 0, "", ErrDevicePhoneBound
		}
	}

	// 已使用的卡密：同一台设备重复激活直接放行，换设备则拦截。
	if status == "used" {
		if boundDeviceID == deviceID {
			if codePhone != "" && codePhone != phone && deviceAllowRebind != 1 {
				return nil, 0, "", ErrPhoneMismatch
			}
			if _, err := tx.Exec(`UPDATE devices SET phone=?, allow_rebind=0 WHERE device_id=?`, phone, deviceID); err != nil {
				return nil, 0, "", err
			}
			if _, err := tx.Exec(`UPDATE activation_codes SET phone=? WHERE code=?`, phone, code); err != nil {
				return nil, 0, "", err
			}
			var expireAt int64
			var subPlanID string
			err = tx.QueryRow(`SELECT plan_id,expire_at FROM subscriptions WHERE device_id=?`, deviceID).Scan(&subPlanID, &expireAt)
			if errors.Is(err, sql.ErrNoRows) {
				expireAt = now + int64(plan.DurationDays)*86400
				if _, err := tx.Exec(
					`INSERT INTO subscriptions (device_id,plan_id,expire_at,updated_at) VALUES (?,?,?,?)`,
					deviceID, plan.ID, expireAt, now,
				); err != nil {
					return nil, 0, "", err
				}
			} else if err != nil {
				return nil, 0, "", err
			}
			if _, err := tx.Exec(`UPDATE tokens SET revoked=1 WHERE device_id=?`, deviceID); err != nil {
				return nil, 0, "", err
			}
			token, err := newToken()
			if err != nil {
				return nil, 0, "", err
			}
			if _, err := tx.Exec(`INSERT INTO tokens (token,device_id,created_at,revoked) VALUES (?,?,?,0)`, token, deviceID, now); err != nil {
				return nil, 0, "", err
			}
			if err := tx.Commit(); err != nil {
				return nil, 0, "", err
			}
			return plan, expireAt, token, nil
		}

		// 换设备：必须先在旧设备上打开“允许换绑”。
		var oldAllowRebind int
		if err := tx.QueryRow(`SELECT allow_rebind FROM devices WHERE device_id=?`, boundDeviceID).Scan(&oldAllowRebind); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, 0, "", ErrCodeUsed
			}
			return nil, 0, "", err
		}
		if oldAllowRebind != 1 {
			return nil, 0, "", ErrCodeUsed
		}
		var expireAt int64
		var oldPlanID string
		err = tx.QueryRow(`SELECT plan_id,expire_at FROM subscriptions WHERE device_id=?`, boundDeviceID).Scan(&oldPlanID, &expireAt)
		if errors.Is(err, sql.ErrNoRows) {
			expireAt = now + int64(plan.DurationDays)*86400
		} else if err != nil {
			return nil, 0, "", err
		}
		if _, err := tx.Exec(`UPDATE tokens SET revoked=1 WHERE device_id=?`, boundDeviceID); err != nil {
			return nil, 0, "", err
		}
		if _, err := tx.Exec(`DELETE FROM subscriptions WHERE device_id=?`, boundDeviceID); err != nil {
			return nil, 0, "", err
		}
		if _, err := tx.Exec(`UPDATE devices SET allow_rebind=0 WHERE device_id=?`, boundDeviceID); err != nil {
			return nil, 0, "", err
		}
		if devStatus == "" {
			if _, err := tx.Exec(`INSERT INTO devices (device_id,status,phone,created_at) VALUES (?,'active',?,?)`, deviceID, phone, now); err != nil {
				return nil, 0, "", err
			}
		} else if _, err := tx.Exec(`UPDATE devices SET phone=?, allow_rebind=0 WHERE device_id=?`, phone, deviceID); err != nil {
			return nil, 0, "", err
		}
		if _, err := tx.Exec(
			`INSERT INTO subscriptions (device_id,plan_id,expire_at,updated_at) VALUES (?,?,?,?)
			 ON CONFLICT(device_id) DO UPDATE SET plan_id=excluded.plan_id, expire_at=excluded.expire_at, updated_at=excluded.updated_at`,
			deviceID, plan.ID, expireAt, now,
		); err != nil {
			return nil, 0, "", err
		}
		if _, err := tx.Exec(`UPDATE activation_codes SET device_id=?, phone=? WHERE code=?`, deviceID, phone, code); err != nil {
			return nil, 0, "", err
		}
		if _, err := tx.Exec(`UPDATE tokens SET revoked=1 WHERE device_id=?`, deviceID); err != nil {
			return nil, 0, "", err
		}
		token, err := newToken()
		if err != nil {
			return nil, 0, "", err
		}
		if _, err := tx.Exec(`INSERT INTO tokens (token,device_id,created_at,revoked) VALUES (?,?,?,0)`, token, deviceID, now); err != nil {
			return nil, 0, "", err
		}
		if err := tx.Commit(); err != nil {
			return nil, 0, "", err
		}
		return plan, expireAt, token, nil
	}

	if !plan.Enabled {
		return nil, 0, "", ErrPlanDisabled
	}
	if devStatus == "" {
		if _, err := tx.Exec(`INSERT INTO devices (device_id,status,phone,created_at) VALUES (?,'active',?,?)`, deviceID, phone, now); err != nil {
			return nil, 0, "", err
		}
	} else {
		if _, err := tx.Exec(`UPDATE devices SET phone=? WHERE device_id=?`, phone, deviceID); err != nil {
			return nil, 0, "", err
		}
	}

	var currentExpire int64
	var curPlan string
	err = tx.QueryRow(`SELECT plan_id,expire_at FROM subscriptions WHERE device_id=?`, deviceID).Scan(&curPlan, &currentExpire)
	if errors.Is(err, sql.ErrNoRows) {
		currentExpire = 0
	} else if err != nil {
		return nil, 0, "", err
	}

	base := now
	if currentExpire > base {
		base = currentExpire
	}
	newExpire := base + int64(plan.DurationDays)*86400
	if _, err := tx.Exec(
		`INSERT INTO subscriptions (device_id,plan_id,expire_at,updated_at) VALUES (?,?,?,?)
		 ON CONFLICT(device_id) DO UPDATE SET plan_id=excluded.plan_id, expire_at=excluded.expire_at, updated_at=excluded.updated_at`,
		deviceID, plan.ID, newExpire, now,
	); err != nil {
		return nil, 0, "", err
	}
	if _, err := tx.Exec(
		`UPDATE activation_codes SET status='used', device_id=?, phone=?, activated_at=? WHERE code=?`,
		deviceID, phone, now, code,
	); err != nil {
		return nil, 0, "", err
	}
	if _, err := tx.Exec(`UPDATE tokens SET revoked=1 WHERE device_id=?`, deviceID); err != nil {
		return nil, 0, "", err
	}
	token, err := newToken()
	if err != nil {
		return nil, 0, "", err
	}
	if _, err := tx.Exec(`INSERT INTO tokens (token,device_id,created_at,revoked) VALUES (?,?,?,0)`, token, deviceID, now); err != nil {
		return nil, 0, "", err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, "", err
	}
	return plan, newExpire, token, nil
}

// ---------- tokens ----------

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", b), nil
}

func (s *Store) ResolveToken(token string) (*Subscription, error) {
	var deviceID string
	var revoked int
	err := s.db.QueryRow(`SELECT device_id,revoked FROM tokens WHERE token=?`, token).Scan(&deviceID, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, err
	}
	if revoked == 1 {
		return nil, ErrTokenInvalid
	}
	status, err := s.deviceStatus(deviceID)
	if err != nil {
		return nil, err
	}
	if status == "banned" {
		return nil, ErrDeviceBanned
	}
	sub, err := s.GetSubscription(deviceID)
	if err != nil {
		return nil, err
	}
	if sub == nil || sub.ExpireAt <= time.Now().Unix() {
		return nil, ErrSubExpired
	}
	return sub, nil
}

// DeviceIDByToken 只解析 token 对应的设备，不校验 token 是否吊销或订阅是否到期。
// 用于站点配置下发时识别设备，避免旧 token 导致直播源绑定失效。
func (s *Store) DeviceIDByToken(token string) (string, error) {
	var deviceID string
	err := s.db.QueryRow(`SELECT device_id FROM tokens WHERE token=?`, token).Scan(&deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrTokenInvalid
	}
	return deviceID, err
}

// ---------- sites ----------

func (s *Store) CreateSite(site Site) error {
	enabled := 0
	if site.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO sites (id,name,grp,config,enabled) VALUES (?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name, grp=excluded.grp, config=excluded.config, enabled=excluded.enabled`,
		site.ID, site.Name, site.Group, site.Config, enabled,
	)
	return err
}

func (s *Store) DeleteSite(id string) error {
	res, err := s.db.Exec(`DELETE FROM sites WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("站点不存在: %s", id)
	}
	return nil
}

func (s *Store) ListSites() ([]Site, error) {
	rows, err := s.db.Query(`SELECT id,name,grp,config,enabled FROM sites ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Site, 0)
	for rows.Next() {
		var site Site
		var enabled int
		if err := rows.Scan(&site.ID, &site.Name, &site.Group, &site.Config, &enabled); err != nil {
			return nil, err
		}
		site.Enabled = enabled == 1
		out = append(out, site)
	}
	return out, rows.Err()
}

func (s *Store) SiteConfig(id string) (string, bool, error) {
	var cfg string
	var enabled int
	err := s.db.QueryRow(`SELECT config,enabled FROM sites WHERE id=?`, id).Scan(&cfg, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return cfg, enabled == 1, nil
}

func (s *Store) SitesByGroups(groups []string) ([]Site, error) {
	if len(groups) == 0 {
		return []Site{}, nil
	}
	all, err := s.ListSites()
	if err != nil {
		return nil, err
	}
	inGroup := func(g string) bool {
		for _, x := range groups {
			if x == g {
				return true
			}
		}
		return false
	}
	out := make([]Site, 0)
	for _, site := range all {
		if site.Enabled && inGroup(site.Group) {
			out = append(out, site)
		}
	}
	return out, nil
}

// ---------- videos (自制片库) ----------

func (s *Store) CreateVideo(v Video) error {
	enabled := 0
	if v.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO videos (id,title,cover,category,play_url,play_from,remark,content,grp,file_path,enabled)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET title=excluded.title, cover=excluded.cover,
		 category=excluded.category, play_url=excluded.play_url, play_from=excluded.play_from,
		 remark=excluded.remark, content=excluded.content, grp=excluded.grp, file_path=excluded.file_path, enabled=excluded.enabled`,
		v.ID, v.Title, v.Cover, v.Category, v.PlayURL, v.PlayFrom, v.Remark, v.Content, v.Group, v.FilePath, enabled,
	)
	return err
}

func (s *Store) ListVideos() ([]Video, error) {
	rows, err := s.db.Query(
		`SELECT id,title,cover,category,play_url,play_from,remark,content,grp,file_path,enabled
		 FROM videos ORDER BY title`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Video, 0)
	for rows.Next() {
		var v Video
		var enabled int
		if err := rows.Scan(&v.ID, &v.Title, &v.Cover, &v.Category, &v.PlayURL, &v.PlayFrom, &v.Remark, &v.Content, &v.Group, &v.FilePath, &enabled); err != nil {
			return nil, err
		}
		v.Enabled = enabled == 1
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) ListVideoCategories() ([]string, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT category FROM videos WHERE enabled=1 AND category<>'' ORDER BY category`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) VideosByCategory(category string) ([]Video, error) {
	all, err := s.ListVideos()
	if err != nil {
		return nil, err
	}
	out := make([]Video, 0)
	for _, v := range all {
		if v.Enabled && v.Category == category {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *Store) GetVideoByID(id string) (*Video, error) {
	rows, err := s.db.Query(
		`SELECT id,title,cover,category,play_url,play_from,remark,content,grp,file_path,enabled
		 FROM videos WHERE id=?`, id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, fmt.Errorf("视频不存在: %s", id)
	}
	var v Video
	var enabled int
	if err := rows.Scan(&v.ID, &v.Title, &v.Cover, &v.Category, &v.PlayURL, &v.PlayFrom, &v.Remark, &v.Content, &v.Group, &v.FilePath, &enabled); err != nil {
		return nil, err
	}
	v.Enabled = enabled == 1
	return &v, nil
}

func (s *Store) DeleteVideo(id string) error {
	res, err := s.db.Exec(`DELETE FROM videos WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("视频不存在: %s", id)
	}
	return nil
}

func (s *Store) SetVideoEnabled(id string, enabled bool) error {
	value := 0
	if enabled {
		value = 1
	}
	res, err := s.db.Exec(`UPDATE videos SET enabled=? WHERE id=?`, value, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("视频不存在: %s", id)
	}
	return nil
}

// ---------- categories ----------

func (s *Store) CreateCategory(c Category) error {
	enabled := 0
	if c.Enabled {
		enabled = 1
	}
	access := c.Access
	if access != "member" {
		access = "free"
	}
	_, err := s.db.Exec(
		`INSERT INTO categories (id,name,sort,access,enabled) VALUES (?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name, sort=excluded.sort, access=excluded.access, enabled=excluded.enabled`,
		c.ID, c.Name, c.Sort, access, enabled,
	)
	return err
}

func (s *Store) ListCategories() ([]Category, error) {
	rows, err := s.db.Query(`SELECT id,name,sort,access,enabled FROM categories ORDER BY sort ASC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Category, 0)
	for rows.Next() {
		var c Category
		var enabled int
		if err := rows.Scan(&c.ID, &c.Name, &c.Sort, &c.Access, &enabled); err != nil {
			return nil, err
		}
		c.Enabled = enabled == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ListEnabledCategoryNames(freeOnly bool) ([]string, error) {
	all, err := s.ListCategories()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0)
	for _, c := range all {
		if c.Enabled && (!freeOnly || c.Access != "member") {
			out = append(out, c.Name)
		}
	}
	if len(all) == 0 {
		// 分类表为空时，回退到视频的分类去重，保证现有视频仍能显示
		return s.ListVideoCategories()
	}
	return out, nil
}

func (s *Store) DeleteCategory(id string) error {
	res, err := s.db.Exec(`DELETE FROM categories WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("分类不存在: %s", id)
	}
	return nil
}

func (s *Store) SetCategoryEnabled(id string, enabled bool) error {
	value := 0
	if enabled {
		value = 1
	}
	res, err := s.db.Exec(`UPDATE categories SET enabled=? WHERE id=?`, value, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("分类不存在: %s", id)
	}
	return nil
}

// ---------- live sources ----------

func (s *Store) CreateLiveSource(ls LiveSource) error {
	enabled := 0
	if ls.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO live_sources (id,name,url,pic,sort,enabled) VALUES (?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET name=excluded.name, url=excluded.url, pic=excluded.pic, sort=excluded.sort, enabled=excluded.enabled`,
		ls.ID, ls.Name, ls.URL, ls.Pic, ls.Sort, enabled,
	)
	return err
}

func (s *Store) ListLiveSources() ([]LiveSource, error) {
	rows, err := s.db.Query(`SELECT id,name,url,pic,sort,enabled FROM live_sources ORDER BY sort ASC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LiveSource, 0)
	for rows.Next() {
		var ls LiveSource
		var enabled int
		if err := rows.Scan(&ls.ID, &ls.Name, &ls.URL, &ls.Pic, &ls.Sort, &enabled); err != nil {
			return nil, err
		}
		ls.Enabled = enabled == 1
		out = append(out, ls)
	}
	return out, rows.Err()
}

func (s *Store) ListEnabledLiveSources() ([]LiveSource, error) {
	all, err := s.ListLiveSources()
	if err != nil {
		return nil, err
	}
	out := make([]LiveSource, 0)
	for _, ls := range all {
		if ls.Enabled {
			out = append(out, ls)
		}
	}
	return out, nil
}

func (s *Store) SetLiveSourceEnabled(id string, enabled bool) error {
	value := 0
	if enabled {
		value = 1
	}
	res, err := s.db.Exec(`UPDATE live_sources SET enabled=? WHERE id=?`, value, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("直播源不存在: %s", id)
	}
	return nil
}

func (s *Store) DeleteLiveSource(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM device_live_sources WHERE live_source_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE devices SET live_source_id='' WHERE live_source_id=?`, id); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM live_sources WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("直播源不存在: %s", id)
	}
	return tx.Commit()
}

// ---------- app version ----------

func (s *Store) GetAppVersion() (*AppVersion, error) {
	var v AppVersion
	var force, enabled int
	err := s.db.QueryRow(
		`SELECT version_code,version_name,url,changelog,force_update,enabled,updated_at
		 FROM app_versions WHERE id=1`,
	).Scan(&v.VersionCode, &v.VersionName, &v.URL, &v.Changelog, &force, &enabled, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.ForceUpdate = force == 1
	v.Enabled = enabled == 1
	return &v, nil
}

func (s *Store) SetAppVersion(v AppVersion) error {
	force, enabled := 0, 0
	if v.ForceUpdate {
		force = 1
	}
	if v.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO app_versions (id,version_code,version_name,url,changelog,force_update,enabled,updated_at)
		 VALUES (1,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET version_code=excluded.version_code, version_name=excluded.version_name,
		   url=excluded.url, changelog=excluded.changelog, force_update=excluded.force_update,
		   enabled=excluded.enabled, updated_at=excluded.updated_at`,
		v.VersionCode, v.VersionName, v.URL, v.Changelog, force, enabled, time.Now().Unix(),
	)
	return err
}

// ---------- stats ----------

func (s *Store) Stats() (Stats, error) {
	var st Stats
	now := time.Now().Unix()
	soon := now + 7*86400
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM devices`).Scan(&st.TotalDevices)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM subscriptions WHERE expire_at > ?`, now).Scan(&st.ActiveSubs)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM subscriptions WHERE expire_at > ? AND expire_at <= ?`, now, soon).Scan(&st.ExpiringSoon)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM activation_codes WHERE status='unused'`).Scan(&st.CodesUnused)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM activation_codes WHERE status='used'`).Scan(&st.CodesUsed)
	return st, nil
}

// ---------- helpers ----------

func randomCode(n int) string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	rb := make([]byte, n)
	if _, err := rand.Read(rb); err != nil {
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = chars[int(now>>uint(i%8))%len(chars)]
		}
		return string(b)
	}
	for i := range b {
		b[i] = chars[int(rb[i])%len(chars)]
	}
	return string(b)
}

func getPlanTx(tx *sql.Tx, id string) (*Plan, error) {
	var p Plan
	var groups string
	var enabled int
	err := tx.QueryRow(
		`SELECT id,name,price_cents,duration_days,max_devices,site_groups,enabled FROM plans WHERE id=?`,
		id,
	).Scan(&p.ID, &p.Name, &p.PriceCents, &p.DurationDays, &p.MaxDevices, &groups, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("套餐不存在: %s", id)
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(groups), &p.SiteGroups)
	p.Enabled = enabled == 1
	return &p, nil
}

func deviceStatusTx(tx *sql.Tx, deviceID string) (string, error) {
	var status string
	err := tx.QueryRow(`SELECT status FROM devices WHERE device_id=?`, deviceID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return status, err
}
