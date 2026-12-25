package service

import (
	"os"
	"testing"

	"github.com/username/project-erp/backend/internal/shared/testdb"
)

func TestMain(m *testing.M) {
	unlock := testdb.LockIfConfigured()
	code := m.Run()
	unlock()
	os.Exit(code)
}
