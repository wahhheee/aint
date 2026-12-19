package provider

import (
	"context"
	"fmt"

	"github.com/wahhheee/aint/internal/pkg/jsonx"
	"github.com/wahhheee/aint/internal/store"
)

// ValidateStored 在迁移提交前复用正常创建时的规则。只检查本地配置，不读取密钥或连接供应商。
func ValidateStored(ctx context.Context, q store.Querier) error {
	rows, err := q.QueryContext(ctx, `SELECT name,protocol,base_url,COALESCE(headers,'{}'),COALESCE(options,'null'),price_multiplier FROM providers`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var in ProviderInput
		var headers, options string
		if err := rows.Scan(&in.Name, &in.Protocol, &in.BaseURL, &headers, &options, &in.PriceMultiplier); err != nil {
			return err
		}
		if DefaultBaseURL(in.Protocol) == "" || jsonx.Unmarshal([]byte(headers), &in.Headers) != nil || jsonx.Unmarshal([]byte(options), &in.Options) != nil {
			return fmt.Errorf("供应商「%s」的配置无效", in.Name)
		}
		if err := validateProvider(in); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	models, err := q.QueryContext(ctx, "SELECT "+modelColumns+" FROM models")
	if err != nil {
		return err
	}
	defer models.Close()
	for models.Next() {
		m, err := scanModel(models)
		if err != nil {
			return err
		}
		if err := validateModel(*m); err != nil {
			return err
		}
	}
	return models.Err()
}
