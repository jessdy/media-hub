package modelcatalog

import (
	"context"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var modelAliasRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`)

type Store struct {
	Pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

type StoredModel struct {
	ID            uuid.UUID  `json:"id"`
	Alias         string     `json:"alias"`
	Label         string     `json:"label"`
	Description   string     `json:"description"`
	Kind          string     `json:"kind"`
	BaseURL       string     `json:"base_url"`
	HasAPIKey     bool       `json:"has_api_key"`
	ProviderModel string     `json:"provider_model"`
	Strict        bool       `json:"strict"`
	DisabledAt    *time.Time `json:"disabled_at,omitempty"`
	apiKey        string
}

func (m *StoredModel) APIKey() string {
	if m == nil {
		return ""
	}
	return m.apiKey
}

type ModelInput struct {
	Alias         string `json:"alias"`
	Label         string `json:"label"`
	Description   string `json:"description"`
	Kind          string `json:"kind"`
	BaseURL       string `json:"base_url"`
	APIKey        string `json:"api_key"`
	ProviderModel string `json:"provider_model"`
	Strict        bool   `json:"strict"`
}

func (s *Store) EnsureDefaultModels(ctx context.Context) error {
	var n int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_models`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("AI_MODEL_BASE_URL")), "/")
	if base == "" {
		return nil
	}
	provider := strings.TrimSpace(os.Getenv("AI_MODEL_NAME"))
	if provider == "" {
		provider = "chat-default"
	}
	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO ai_models (id, alias, label, description, kind, base_url, api_key, provider_model)
		VALUES ($1, 'chat-default', '默认对话模型', '当前网关的默认模型', 'http', $2, $3, $4)
		ON CONFLICT (alias) DO NOTHING`,
		uuid.MustParse("00000000-0000-4000-8000-000000000011"),
		base, os.Getenv("AI_MODEL_API_KEY"), provider,
	); err != nil {
		return err
	}
	for _, part := range strings.Split(os.Getenv("AI_MODEL_ALIASES"), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		alias, mapped := part, part
		if left, right, ok := strings.Cut(part, "="); ok {
			alias, mapped = strings.TrimSpace(left), strings.TrimSpace(right)
		}
		alias = strings.ToLower(alias)
		if alias == "" || mapped == "" || alias == "chat-default" || !modelAliasRe.MatchString(alias) {
			continue
		}
		if _, err := s.Pool.Exec(ctx, `
			INSERT INTO ai_models (id, alias, label, description, kind, base_url, api_key, provider_model)
			VALUES ($1, $2, $3, '已配置模型别名', 'http', $4, $5, $6)
			ON CONFLICT (alias) DO NOTHING`,
			uuid.New(), alias, alias, base, os.Getenv("AI_MODEL_API_KEY"), mapped,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListStoredModels(ctx context.Context, includeDisabled bool) ([]StoredModel, error) {
	if err := s.EnsureDefaultModels(ctx); err != nil {
		return nil, err
	}
	q := `
		SELECT id, alias, label, description, kind, base_url, api_key <> '', provider_model, strict, disabled_at
		FROM ai_models`
	if !includeDisabled {
		q += ` WHERE disabled_at IS NULL`
	}
	q += ` ORDER BY created_at, alias`
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredModel
	for rows.Next() {
		var item StoredModel
		if err := rows.Scan(&item.ID, &item.Alias, &item.Label, &item.Description, &item.Kind, &item.BaseURL, &item.HasAPIKey, &item.ProviderModel, &item.Strict, &item.DisabledAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if out == nil {
		out = []StoredModel{}
	}
	return out, rows.Err()
}

func (s *Store) ListSyncModels(ctx context.Context) ([]StoredModel, error) {
	if err := s.EnsureDefaultModels(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, alias, label, description, kind, base_url, api_key, api_key <> '', provider_model, strict, disabled_at
		FROM ai_models
		WHERE kind='http' AND disabled_at IS NULL
		ORDER BY created_at, alias`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredModel
	for rows.Next() {
		var item StoredModel
		if err := rows.Scan(&item.ID, &item.Alias, &item.Label, &item.Description, &item.Kind, &item.BaseURL, &item.apiKey, &item.HasAPIKey, &item.ProviderModel, &item.Strict, &item.DisabledAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if out == nil {
		out = []StoredModel{}
	}
	return out, rows.Err()
}

func (s *Store) GetStoredModel(ctx context.Context, id uuid.UUID) (*StoredModel, error) {
	var item StoredModel
	err := s.Pool.QueryRow(ctx, `
		SELECT id, alias, label, description, kind, base_url, api_key, api_key <> '', provider_model, strict, disabled_at
		FROM ai_models WHERE id=$1`, id).
		Scan(&item.ID, &item.Alias, &item.Label, &item.Description, &item.Kind, &item.BaseURL, &item.apiKey, &item.HasAPIKey, &item.ProviderModel, &item.Strict, &item.DisabledAt)
	if err == pgx.ErrNoRows {
		return nil, NotFound("模型不存在")
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Store) CreateStoredModel(ctx context.Context, in ModelInput) (*StoredModel, error) {
	prepared, err := prepareModelInput(in, true)
	if err != nil {
		return nil, err
	}
	alias, err := s.ensureUniqueAlias(ctx, prepared.Alias, prepared.ProviderModel, prepared.Label, uuid.Nil)
	if err != nil {
		return nil, err
	}
	prepared.Alias = alias
	if prepared.Label == "" {
		prepared.Label = prepared.ProviderModel
		if prepared.Label == "" {
			prepared.Label = prepared.Alias
		}
	}
	id := uuid.New()
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO ai_models (id, alias, label, description, kind, base_url, api_key, provider_model, strict)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		id, prepared.Alias, prepared.Label, prepared.Description, prepared.Kind, prepared.BaseURL, prepared.APIKey, prepared.ProviderModel, prepared.Strict)
	if err != nil {
		return nil, Conflict("duplicate", "模型别名已存在或配置无效")
	}
	return s.GetStoredModel(ctx, id)
}

func (s *Store) UpdateStoredModel(ctx context.Context, id uuid.UUID, in ModelInput) (*StoredModel, error) {
	cur, err := s.GetStoredModel(ctx, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Alias) == "" {
		in.Alias = cur.Alias
	}
	prepared, err := prepareModelInput(in, false)
	if err != nil {
		return nil, err
	}
	if prepared.APIKey == "" || prepared.APIKey == "********" {
		prepared.APIKey = cur.apiKey
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE ai_models
		SET alias=$2, label=$3, description=$4, kind=$5, base_url=$6, api_key=$7, provider_model=$8, strict=$9, updated_at=now()
		WHERE id=$1`,
		id, prepared.Alias, prepared.Label, prepared.Description, prepared.Kind, prepared.BaseURL, prepared.APIKey, prepared.ProviderModel, prepared.Strict)
	if err != nil {
		return nil, Conflict("duplicate", "模型别名已存在或配置无效")
	}
	return s.GetStoredModel(ctx, id)
}

func (s *Store) DisableStoredModel(ctx context.Context, id uuid.UUID) error {
	cur, err := s.GetStoredModel(ctx, id)
	if err != nil {
		return err
	}
	if cur.DisabledAt != nil {
		return nil
	}
	var enabled int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_models WHERE disabled_at IS NULL AND kind='http'`).Scan(&enabled); err != nil {
		return err
	}
	if enabled <= 1 {
		return Unprocessable("invalid_model", "至少保留一个可用模型")
	}
	_, err = s.Pool.Exec(ctx, `UPDATE ai_models SET disabled_at=now(), updated_at=now() WHERE id=$1`, id)
	return err
}

func (s *Store) EnableStoredModel(ctx context.Context, id uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE ai_models SET disabled_at=NULL, updated_at=now() WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFound("模型不存在")
	}
	return nil
}

func (s *Store) DeleteStoredModel(ctx context.Context, id uuid.UUID) error {
	cur, err := s.GetStoredModel(ctx, id)
	if err != nil {
		return err
	}
	if cur.DisabledAt == nil && cur.Kind == "http" {
		var enabled int
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_models WHERE disabled_at IS NULL AND kind='http'`).Scan(&enabled); err != nil {
			return err
		}
		if enabled <= 1 {
			return Unprocessable("invalid_model", "至少保留一个可用模型")
		}
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM ai_models WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFound("模型不存在")
	}
	return nil
}

func prepareModelInput(in ModelInput, creating bool) (ModelInput, error) {
	in.Alias = strings.ToLower(strings.TrimSpace(in.Alias))
	in.Label = strings.TrimSpace(in.Label)
	in.Description = strings.TrimSpace(in.Description)
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	in.APIKey = strings.TrimSpace(in.APIKey)
	in.ProviderModel = strings.TrimSpace(in.ProviderModel)
	if in.Kind == "" {
		in.Kind = "http"
	}
	if in.Label == "" {
		in.Label = in.Alias
	}
	if creating && in.Alias != "" && !modelAliasRe.MatchString(in.Alias) {
		return in, BadRequest("模型别名需为小写字母开头的字母、数字或短横线")
	}
	if !creating && in.Alias != "" && !modelAliasRe.MatchString(in.Alias) {
		return in, BadRequest("模型别名需为小写字母开头的字母、数字或短横线")
	}
	if in.Kind != "http" {
		return in, Unprocessable("invalid_model", "模型需要通过接口地址接入")
	}
	if in.BaseURL == "" || in.ProviderModel == "" {
		return in, BadRequest("需要填写接口地址，并拉取模型列表")
	}
	if err := ValidateModelEndpoint(in.BaseURL); err != nil {
		return in, err
	}
	return in, nil
}

func (s *Store) ensureUniqueAlias(ctx context.Context, preferred, provider, label string, except uuid.UUID) (string, error) {
	alias := strings.ToLower(strings.TrimSpace(preferred))
	generated := alias == ""
	if generated {
		seed := provider
		if seed == "" {
			seed = label
		}
		alias = slugModelAlias(seed)
	} else if !modelAliasRe.MatchString(alias) {
		return "", BadRequest("模型别名需为小写字母开头的字母、数字或短横线")
	}
	for n := 0; n < 40; n++ {
		candidate := alias
		if n > 0 {
			candidate = withAliasSuffix(alias, n+1)
		}
		taken, err := s.aliasTaken(ctx, candidate, except)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
		if !generated {
			return "", Conflict("duplicate", "模型别名已存在")
		}
	}
	return "", Conflict("duplicate", "无法生成可用的模型别名")
}

func (s *Store) aliasTaken(ctx context.Context, alias string, except uuid.UUID) (bool, error) {
	var n int
	var err error
	if except == uuid.Nil {
		err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_models WHERE alias=$1`, alias).Scan(&n)
	} else {
		err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_models WHERE alias=$1 AND id <> $2`, alias, except).Scan(&n)
	}
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func ValidateModelEndpoint(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return BadRequest("模型接口地址无效")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Unprocessable("invalid_model", "模型接口只接受 http/https")
	}
	return nil
}
