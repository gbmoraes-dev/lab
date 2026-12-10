package generator

import (
	"strconv"
	"time"
	"worker/internal/env"
)

type Config struct {
	LogFile  string
	APIURL   string
	Steps    int
	Interval time.Duration
	Seed     uint64
}

func LoadConfig() Config {
	steps, _ := strconv.Atoi(env.Get("GENERATOR_STEPS", "10"))
	interval, _ := time.ParseDuration(env.Get("GENERATOR_INTERVAL", "10s"))
	seed, _ := strconv.ParseUint(env.Get("GENERATOR_SEED", "1"), 10, 64)

	return Config{
		LogFile:  env.Get("GENERATOR_LOG_FILE", "logs/generator.log"),
		APIURL:   env.Get("API_URL", "http://localhost:8080"),
		Steps:    steps,
		Interval: interval,
		Seed:     seed,
	}
}
