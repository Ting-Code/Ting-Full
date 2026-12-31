// Package doc 是文档工作台与公开页 /p/{slug}。
package doc

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

const (
	proposalPending  = 1
	proposalAccepted = 2
	proposalRejected = 3
)

var slugClean = regexp.MustCompile(`[^a-z0-9-]+`)

// MaxBodyBytes 是页面正文上限，发布、编辑保存与修改建议一致（2MB）。
const MaxBodyBytes = 2_000_000

type Service struct {
	db  *sql.DB
	ids *store.Snowflake
}

func New(db *sql.DB, ids *store.Snowflake) *Service {
	return &Service{db: db, ids: ids}
}

type DocView struct {
	ID         jsonx.ID   `json:"id"`
	OwnerID    jsonx.ID   `json:"ownerId"`
	Title      string     `json:"title"`
	Slug       string     `json:"slug"`
	Body       string     `json:"body"`
	Version    int        `json:"version"`
	CreatedAt  jsonx.Time `json:"createdAt"`
	UpdatedAt  jsonx.Time `json:"updatedAt"`
	PublicPath string     `json:"publicPath"`
}

type DocSummary struct {
	ID         jsonx.ID   `json:"id"`
	Title      string     `json:"title"`
	Slug       string     `json:"slug"`
	Version    int        `json:"version"`
	UpdatedAt  jsonx.Time `json:"updatedAt"`
	PublicPath string     `json:"publicPath"`
}

type ProposalView struct {
	ID          jsonx.ID   `json:"id"`
	DocID       jsonx.ID   `json:"docId"`
	ProposerID  jsonx.ID   `json:"proposerId"`
	NewBody     string     `json:"newBody"`
	BaseVersion int        `json:"baseVersion"`
	Status      int        `json:"status"`
	CreatedAt   jsonx.Time `json:"createdAt"`
}

type docRow struct {
	id        int64
	ownerID   int64
	title     string
	slug      string
	body      sql.NullString
	version   int
	createdAt jsonx.Time
	updatedAt jsonx.Time
}

func (d *docRow) view() DocView {
	body := ""
	if d.body.Valid {
		body = d.body.String
	}
	return DocView{
		ID: jsonx.ID(d.id), OwnerID: jsonx.ID(d.ownerID), Title: d.title, Slug: d.slug,
		Body: body, Version: d.version, CreatedAt: d.createdAt, UpdatedAt: d.updatedAt,
		PublicPath: "/p/" + d.slug,
	}
}

func (d *docRow) summary() DocSummary {
	return DocSummary{
		ID: jsonx.ID(d.id), Title: d.title, Slug: d.slug, Version: d.version,
		UpdatedAt: d.updatedAt, PublicPath: "/p/" + d.slug,
	}
}

func (s *Service) Create(w http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Title string `json:"title"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if httpx.Blank(req.Title) {
		return nil, httpx.Invalid("title", "请填写标题")
	}
	if utf8.RuneCountInString(req.Title) > 200 {
		return nil, httpx.Invalid("title", "标题过长")
	}
	p := security.MustUser(r)
	title := strings.TrimSpace(req.Title)
	slug, err := s.allocateSlug(r.Context(), "")
	if err != nil {
		return nil, err
	}
	id := s.ids.Next()
	body := defaultHTML(title)
	_, err = s.db.ExecContext(r.Context(), `INSERT INTO doc (id, owner_id, title, slug, body, version, created_by, updated_by)
		VALUES (?,?,?,?,?,1,?,?)`, id, p.UserID, title, slug, body, p.UserID, p.UserID)
	if err != nil {
		return nil, err
	}
	doc, err := s.load(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return doc.view(), nil
}

func (s *Service) Publish(w http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Title string `json:"title"`
		Slug  string `json:"slug"`
		HTML  string `json:"html"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(req.Title) > 200 {
		return nil, httpx.Invalid("title", "标题过长")
	}
	if utf8.RuneCountInString(req.Slug) > 64 {
		return nil, httpx.Invalid("slug", "短码过长")
	}
	if httpx.Blank(req.HTML) {
		return nil, httpx.Invalid("html", "请提供 HTML")
	}
	if len(req.HTML) > MaxBodyBytes {
		return nil, httpx.Invalid("html", "HTML 过大")
	}
	p := security.MustUser(r)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "未命名页面"
	}
	wanted := normalizeSlug(req.Slug)
	slug, err := s.allocateSlug(r.Context(), wanted)
	if err != nil {
		return nil, err
	}
	id := s.ids.Next()
	_, err = s.db.ExecContext(r.Context(), `INSERT INTO doc (id, owner_id, title, slug, body, version, created_by, updated_by)
		VALUES (?,?,?,?,?,1,?,?)`, id, p.UserID, title, slug, req.HTML, p.UserID, p.UserID)
	if err != nil {
		if store.IsDuplicate(err) {
			return nil, httpx.Conflict("短码已被占用，请换一个")
		}
		return nil, err
	}
	doc, err := s.load(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return doc.view(), nil
}

func (s *Service) Page(w http.ResponseWriter, r *http.Request) (any, error) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	total, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) FROM doc WHERE owner_id = ? AND deleted = 0", p.UserID)
	if err != nil {
		return nil, err
	}
	list, err := store.List(r.Context(), s.db, func(rows *sql.Rows, v *docRow) error {
		return rows.Scan(&v.id, &v.title, &v.slug, &v.version, &v.updatedAt)
	}, "SELECT id, title, slug, version, updated_at FROM doc WHERE owner_id = ? AND deleted = 0 ORDER BY id DESC LIMIT ? OFFSET ?",
		p.UserID, page.Size, page.Offset())
	if err != nil {
		return nil, err
	}
	out := make([]DocSummary, len(list))
	for i := range list {
		out[i] = list[i].summary()
	}
	return httpx.NewPage(out, total, page), nil
}

func (s *Service) Detail(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	doc, err := s.requireOwned(r.Context(), id, security.MustUser(r).UserID)
	if err != nil {
		return nil, err
	}
	return doc.view(), nil
}

func (s *Service) Update(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var req struct {
		Title   string `json:"title"`
		Body    string `json:"body"`
		Version *int   `json:"version"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if httpx.Blank(req.Title) {
		return nil, httpx.Invalid("title", "请填写标题")
	}
	if utf8.RuneCountInString(req.Title) > 200 {
		return nil, httpx.Invalid("title", "标题过长")
	}
	if len(req.Body) > MaxBodyBytes {
		return nil, httpx.Invalid("body", "正文过长")
	}
	if req.Version == nil || *req.Version < 1 {
		return nil, httpx.Invalid("version", "请提供版本号")
	}
	p := security.MustUser(r)
	if _, err := s.requireOwned(r.Context(), id, p.UserID); err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(r.Context(), `UPDATE doc SET title = ?, body = ?, version = version + 1, updated_by = ?
		WHERE id = ? AND owner_id = ? AND version = ? AND deleted = 0`,
		strings.TrimSpace(req.Title), req.Body, p.UserID, id, p.UserID, *req.Version)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, httpx.Conflict("页面已被更新，请刷新后重试")
	}
	doc, err := s.load(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return doc.view(), nil
}

func (s *Service) Propose(w http.ResponseWriter, r *http.Request) (any, error) {
	docID, err := httpx.PathID(r, "docId")
	if err != nil {
		return nil, err
	}
	var req struct {
		NewBody     string `json:"newBody"`
		BaseVersion *int   `json:"baseVersion"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if len(req.NewBody) > MaxBodyBytes {
		return nil, httpx.Invalid("newBody", "正文过长")
	}
	if req.BaseVersion == nil || *req.BaseVersion < 1 {
		return nil, httpx.Invalid("baseVersion", "请提供基于的版本号")
	}
	p := security.MustUser(r)
	doc, err := s.requireOwned(r.Context(), docID, p.UserID)
	if err != nil {
		return nil, err
	}
	id := s.ids.Next()
	body := req.NewBody
	_, err = s.db.ExecContext(r.Context(), `INSERT INTO doc_proposal (id, doc_id, proposer_id, new_body, base_version, status)
		VALUES (?,?,?,?,?,1)`, id, docID, p.UserID, body, *req.BaseVersion)
	if err != nil {
		return nil, err
	}
	still, err := s.load(r.Context(), docID)
	if err != nil {
		return nil, err
	}
	if still.version != doc.version || nullBody(still) != nullBody(doc) {
		return nil, httpx.Internal("提议过程意外改动了文档")
	}
	return ProposalView{
		ID: jsonx.ID(id), DocID: jsonx.ID(docID), ProposerID: jsonx.ID(p.UserID),
		NewBody: body, BaseVersion: *req.BaseVersion, Status: proposalPending, CreatedAt: jsonx.Now(),
	}, nil
}

func (s *Service) ListProposals(w http.ResponseWriter, r *http.Request) (any, error) {
	docID, err := httpx.PathID(r, "docId")
	if err != nil {
		return nil, err
	}
	if _, err := s.requireOwned(r.Context(), docID, security.MustUser(r).UserID); err != nil {
		return nil, err
	}
	list, err := store.List(r.Context(), s.db, func(rows *sql.Rows, v *ProposalView) error {
		return rows.Scan(&v.ID, &v.DocID, &v.ProposerID, &v.NewBody, &v.BaseVersion, &v.Status, &v.CreatedAt)
	}, `SELECT id, doc_id, proposer_id, new_body, base_version, status, created_at
		FROM doc_proposal WHERE doc_id = ? AND status = 1 ORDER BY id DESC`, docID)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []ProposalView{}
	}
	return list, nil
}

func (s *Service) AcceptProposal(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	var proposal struct {
		docID, proposerID int64
		newBody           string
		baseVersion       int
		status            int
	}
	err = s.db.QueryRowContext(r.Context(), "SELECT doc_id, proposer_id, new_body, base_version, status FROM doc_proposal WHERE id = ?", id).
		Scan(&proposal.docID, &proposal.proposerID, &proposal.newBody, &proposal.baseVersion, &proposal.status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.NotFound("建议不存在")
	}
	if err != nil {
		return nil, err
	}
	if proposal.status != proposalPending {
		return nil, httpx.Conflict("建议已处理")
	}
	doc, err := s.requireOwned(r.Context(), proposal.docID, p.UserID)
	if err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(r.Context(), `UPDATE doc SET body = ?, version = version + 1, updated_by = ?
		WHERE id = ? AND owner_id = ? AND version = ? AND deleted = 0`,
		proposal.newBody, p.UserID, doc.id, p.UserID, proposal.baseVersion)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		_, _ = s.db.ExecContext(r.Context(), "UPDATE doc_proposal SET status = ? WHERE id = ? AND status = 1", proposalRejected, id)
		return nil, httpx.Conflict("文档版本已变，建议已拒绝，请重新提议")
	}
	cas, err := s.db.ExecContext(r.Context(), "UPDATE doc_proposal SET status = ? WHERE id = ? AND status = 1", proposalAccepted, id)
	if err != nil {
		return nil, err
	}
	if n, _ := cas.RowsAffected(); n == 0 {
		return nil, httpx.Conflict("建议已被处理")
	}
	fresh, err := s.load(r.Context(), doc.id)
	if err != nil {
		return nil, err
	}
	return fresh.view(), nil
}


func (s *Service) Delete(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	if _, err := s.requireOwned(r.Context(), id, p.UserID); err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(r.Context(),
		`UPDATE doc SET deleted = 1, updated_by = ? WHERE id = ? AND owner_id = ? AND deleted = 0`,
		p.UserID, id, p.UserID)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, httpx.NotFound("页面不存在")
	}
	return nil, nil
}

// Public 渲染公开页；空正文返回占位 HTML。
func (s *Service) Public(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var body sql.NullString
	err := s.db.QueryRowContext(r.Context(), "SELECT body FROM doc WHERE slug = ? AND deleted = 0 LIMIT 1", slug).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Fail(w, r, httpx.NotFound("页面不存在"))
		return
	}
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	html := "<!DOCTYPE html><html><body><p>空页面</p></body></html>"
	if body.Valid && strings.TrimSpace(body.String) != "" {
		html = body.String
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-forms allow-popups allow-modals allow-downloads")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

func (s *Service) load(ctx context.Context, id int64) (*docRow, error) {
	d := &docRow{}
	err := s.db.QueryRowContext(ctx, `SELECT id, owner_id, title, slug, body, version, created_at, updated_at
		FROM doc WHERE id = ? AND deleted = 0`, id).
		Scan(&d.id, &d.ownerID, &d.title, &d.slug, &d.body, &d.version, &d.createdAt, &d.updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.NotFound("页面不存在")
	}
	return d, err
}

func (s *Service) requireOwned(ctx context.Context, id, userID int64) (*docRow, error) {
	d, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if d.ownerID != userID {
		return nil, httpx.Forbidden("无权操作该页面")
	}
	return d, nil
}

func (s *Service) allocateSlug(ctx context.Context, preferred string) (string, error) {
	if preferred != "" {
		n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM doc WHERE slug = ?", preferred)
		if err != nil {
			return "", err
		}
		if n > 0 {
			return "", httpx.Conflict("短码已被占用，请换一个")
		}
		return preferred, nil
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	for i := 0; i < 8; i++ {
		candidate := randomSlug(alphabet, 10)
		n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM doc WHERE slug = ?", candidate)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return candidate, nil
		}
	}
	return "", httpx.Internal("无法分配短码，请重试")
}

func normalizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = slugClean.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}

func randomSlug(alphabet string, n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	out := make([]byte, n)
	for i, v := range buf {
		out[i] = alphabet[int(v)%len(alphabet)]
	}
	return string(out)
}

func defaultHTML(title string) string {
	safe := title
	if safe == "" {
		safe = "未命名页面"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>%s</title>
  <style>
    body { font-family: system-ui, sans-serif; margin: 2rem; line-height: 1.6; }
    h1 { margin-top: 0; }
  </style>
</head>
<body>
  <h1>%s</h1>
  <p>在编辑器里改这段 HTML，保存后可通过公开链接访问。</p>
</body>
</html>
`, safe, safe)
}

func nullBody(d *docRow) string {
	if d.body.Valid {
		return d.body.String
	}
	return ""
}