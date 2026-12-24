package main

import (
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/leyia"
)

// The official server owns the lifetime. Drain its queues before stopping us.
func startLeyiaUsage(cfg *config.Config) func() {
	return leyia.Start(cfg.Database.DSNWithTimezone(cfg.Timezone))
}
