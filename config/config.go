package config

import (
	"errors"
	"io/fs"
	"log"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

// Configurations is everything read from config.yaml.
type Configurations struct {
	OPENAI        OpenAI
	TAVILY        Tavily
	MaxIterations int `mapstructure:"max_iterations"`
	MaxAttempts   int `mapstructure:"max_attempts"`
	MaxSearches   int `mapstructure:"max_searches"`
	MaxRunsPerDay int `mapstructure:"max_runs_per_day"`
	Port          string
}

// PlannerModel runs the planner and critic at temperature 0. Model runs the
// analyse engine, judge and final answer. WorkerModel runs the research engine,
// so it must support tool calling.
type OpenAI struct {
	APIKey       string `mapstructure:"api_key"`
	BaseURL      string `mapstructure:"base_url"`
	Model        string
	PlannerModel string `mapstructure:"planner_model"`
	WorkerModel  string `mapstructure:"worker_model"`
}

type Tavily struct {
	APIKey string `mapstructure:"api_key"`
}

var appConfig *Configurations

// GetAppConfig loads the config once. Environment variables override the file,
// e.g. openai.api_key -> OPENAI_API_KEY.
func GetAppConfig(file, path string) *Configurations {
	if appConfig != nil {
		return appConfig
	}

	v := viper.NewWithOptions(viper.ExperimentalBindStruct())
	v.SetConfigFile(filepath.Join(path, file))
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	v.SetDefault("max_iterations", 3)
	v.SetDefault("max_attempts", 2)
	v.SetDefault("max_searches", 3)
	v.SetDefault("max_runs_per_day", 20)
	v.SetDefault("port", "8080")
	v.SetDefault("openai.planner_model", "gpt-5.4")

	if err := v.ReadInConfig(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("config: read %s: %v", file, err)
	}

	var conf Configurations
	if err := v.Unmarshal(&conf); err != nil {
		log.Fatalf("config: parse %s: %v", file, err)
	}
	appConfig = &conf
	return appConfig
}
