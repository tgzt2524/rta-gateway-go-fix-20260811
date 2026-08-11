package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

type RouteConfig struct {
	Name            string                 `yaml:"name"`
	ChannelPath     string                 `yaml:"channel_path"`
	ChannelAdapter  string                 `yaml:"channel_adapter"`
	CustomerAdapter string                 `yaml:"customer_adapter"`
	CustomerURL     string                 `yaml:"customer_url"`
	CustomerConfig  map[string]interface{} `yaml:"customer_config"`
	TimeoutMs       int                    `yaml:"timeout_ms"`
	Method          string                 `yaml:"method"`
	Gzip            bool                   `yaml:"gzip"`
	TestMode        bool                   `yaml:"test_mode"`
	Debug           bool                   `yaml:"debug"`
	Enabled         *bool                  `yaml:"enabled"`
	MaxQPS          int                    `yaml:"max_qps"`
	LogLevel        string                 `yaml:"log_level"`
	// 每路由独立的曝光配置
	ExposureEnabled              bool    `yaml:"exposure_enabled"`
	ExposureTargetCTR            float64 `yaml:"exposure_target_ctr"`
	ExposureMaxSupplementPerReq  int     `yaml:"exposure_max_supplement_per_req"`
	ExposureMinClicksBeforeStart int     `yaml:"exposure_min_clicks_before_start"`
}

type GlobalConfig struct {
	MaxConnections     int `yaml:"max_connections"`
	MaxConnsPerHost    int `yaml:"max_connections_per_host"`
	KeepaliveTimeout   int `yaml:"keepalive_timeout"`
	FallbackStatusCode int `yaml:"fallback_status_code"`
}

type ExposureConfig struct {
	Enabled              bool    `yaml:"enabled"`
	TargetCTR            float64 `yaml:"target_ctr"`              // 目标点击率，如20.0表示20%
	MaxSupplementPerReq  int     `yaml:"max_supplement_per_req"`  // 每次点击最多补发PV数
	MinClicksBeforeStart int     `yaml:"min_clicks_before_start"` // 冷启动：积累多少点击后才开始补
}

type GatewayConfig struct {
	Routes   []RouteConfig  `yaml:"routes"`
	Global   GlobalConfig   `yaml:"global"`
	Redis    RedisConfig    `yaml:"redis"`
	Exposure ExposureConfig `yaml:"exposure"`
	MySQL    MySQLConfig    `yaml:"mysql"`
	AI       AIConfig       `yaml:"ai"`
}

// AIConfig 智能助手配置
type AIConfig struct {
	Enabled   bool            `yaml:"enabled"`
	LLM       LLMConfig       `yaml:"llm"`       // 对话模型 (DeepSeek)
	Embedding EmbeddingConfig `yaml:"embedding"` // 向量模型 (通义千问)
	RAG       RAGConfig       `yaml:"rag"`
	Alert     AlertConfig     `yaml:"alert"`
	Chat      ChatConfig      `yaml:"chat"`
}

// LLMConfig 对话模型配置 (DeepSeek / OpenAI 兼容)
type LLMConfig struct {
	APIKey      string  `yaml:"api_key"`
	Model       string  `yaml:"model"`
	BaseURL     string  `yaml:"base_url"`
	MaxTokens   int     `yaml:"max_tokens"`
	Temperature float64 `yaml:"temperature"`
}

// EmbeddingConfig 向量模型配置 (通义千问)
type EmbeddingConfig struct {
	APIKey  string `yaml:"api_key"`
	Model   string `yaml:"model"`
	BaseURL string `yaml:"base_url"`
}

type RAGConfig struct {
	DocsPath  string `yaml:"docs_path"`
	ChunkSize int    `yaml:"chunk_size"`
	TopK      int    `yaml:"top_k"`
}

type AlertConfig struct {
	CheckInterval int             `yaml:"check_interval"`
	Thresholds    AlertThresholds `yaml:"thresholds"`
}

type AlertThresholds struct {
	RTATimeoutRate float64 `yaml:"rta_timeout_rate"`
	RedisMemory    float64 `yaml:"redis_memory"`
	DiskUsage      float64 `yaml:"disk_usage"`
	Goroutines     int     `yaml:"goroutines"`
}

type ChatConfig struct {
	MaxHistory int `yaml:"max_history"`
	SessionTTL int `yaml:"session_ttl"`
}

type MySQLConfig struct {
	DSN     string `yaml:"dsn"`
	Enabled bool   `yaml:"enabled"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

func Load(path string) (*GatewayConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg GatewayConfig
	if err := yaml.Unmarshal([]byte(os.ExpandEnv(string(data))), &cfg); err != nil {
		return nil, err
	}
	for i := range cfg.Routes {
		if cfg.Routes[i].TimeoutMs == 0 {
			cfg.Routes[i].TimeoutMs = 80
		}
		if cfg.Routes[i].Method == "" {
			cfg.Routes[i].Method = "POST"
		}
		if cfg.Routes[i].LogLevel == "" {
			cfg.Routes[i].LogLevel = "all"
		}
	}
	if cfg.Exposure.TargetCTR == 0 {
		cfg.Exposure.TargetCTR = 20.0
	}
	if cfg.Exposure.MaxSupplementPerReq == 0 {
		cfg.Exposure.MaxSupplementPerReq = 5
	}
	if cfg.Exposure.MinClicksBeforeStart == 0 {
		cfg.Exposure.MinClicksBeforeStart = 10
	}
	// AI 助手默认值
	if cfg.AI.Enabled {
		// 对话模型默认 DeepSeek
		if cfg.AI.LLM.Model == "" {
			cfg.AI.LLM.Model = "deepseek-chat"
		}
		if cfg.AI.LLM.BaseURL == "" {
			cfg.AI.LLM.BaseURL = "https://api.deepseek.com/v1"
		}
		if cfg.AI.LLM.MaxTokens == 0 {
			cfg.AI.LLM.MaxTokens = 2000
		}
		if cfg.AI.LLM.Temperature == 0 {
			cfg.AI.LLM.Temperature = 0.7
		}
		// 向量模型默认通义千问
		if cfg.AI.Embedding.Model == "" {
			cfg.AI.Embedding.Model = "text-embedding-v2"
		}
		if cfg.AI.Embedding.BaseURL == "" {
			cfg.AI.Embedding.BaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
		}
		if cfg.AI.RAG.ChunkSize == 0 {
			cfg.AI.RAG.ChunkSize = 500
		}
		if cfg.AI.RAG.TopK == 0 {
			cfg.AI.RAG.TopK = 5
		}
		if cfg.AI.Alert.CheckInterval == 0 {
			cfg.AI.Alert.CheckInterval = 60
		}
		if cfg.AI.Alert.Thresholds.RTATimeoutRate == 0 {
			cfg.AI.Alert.Thresholds.RTATimeoutRate = 5.0
		}
		if cfg.AI.Alert.Thresholds.RedisMemory == 0 {
			cfg.AI.Alert.Thresholds.RedisMemory = 80
		}
		if cfg.AI.Alert.Thresholds.DiskUsage == 0 {
			cfg.AI.Alert.Thresholds.DiskUsage = 85
		}
		if cfg.AI.Alert.Thresholds.Goroutines == 0 {
			cfg.AI.Alert.Thresholds.Goroutines = 2000
		}
		if cfg.AI.Chat.MaxHistory == 0 {
			cfg.AI.Chat.MaxHistory = 10
		}
		if cfg.AI.Chat.SessionTTL == 0 {
			cfg.AI.Chat.SessionTTL = 3600
		}
	}
	// API Key 优先从环境变量读取
	if envKey := os.Getenv("DEEPSEEK_API_KEY"); envKey != "" {
		cfg.AI.LLM.APIKey = envKey
	}
	if envKey := os.Getenv("QWEN_API_KEY"); envKey != "" {
		cfg.AI.Embedding.APIKey = envKey
	}
	return &cfg, nil
}
