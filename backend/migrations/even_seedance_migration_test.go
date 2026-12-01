package migrations

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration235AddsEvenSeedanceQuotaPlatform(t *testing.T) {
	raw, err := FS.ReadFile("235_user_platform_quotas_add_even_seedance.sql")
	require.NoError(t, err)
	sql := string(raw)
	require.Contains(t, sql, "'even-seedance'")
	require.Contains(t, sql, "'jyy-seedance'")
	require.Contains(t, sql, "'shuikule-seedance'")
	require.Contains(t, sql, "'kyy-wan'")
	require.Contains(t, sql, "'seedance-hub'")
	require.Contains(t, sql, "SELECT DISTINCT platform")
	require.Contains(t, sql, "user_platform_quotas_platform_check")
}
