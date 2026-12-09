package registry

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

type ExchangeConfig struct {
	Name    string `yaml:"name"`
	Type    string `yaml:"type"`
	Durable bool   `yaml:"durable"`
}

type QueueConfig struct {
	Name    string `yaml:"name"`
	Durable bool   `yaml:"durable"`
	DLQ     string `yaml:"dlq"`
}

type BindingConfig struct {
	Exchange   string `yaml:"exchange"`
	QueueKey   string `yaml:"queue_key"`
	RoutingKey string `yaml:"routing_key"`
}

type RabbitMQTopologyConfig struct {
	Exchanges []ExchangeConfig       `yaml:"exchanges"`
	Queues    map[string]QueueConfig `yaml:"queues"`
	Bindings  []BindingConfig        `yaml:"bindings"`
}

type Config struct {
	Server struct {
		GRPCPort string
		HTTPPort string
	}
	Infrastructure struct {
		Retry struct {
			MaxAttempts  int           `yaml:"maxAttempts"`
			DelaySeconds time.Duration `yaml:"delaySeconds"`
		} `yaml:"retry"`
	}
	Redis struct {
		URL string
	}
	Postgres struct {
		Host, Database, User, Password, SSLMode string
		Port                                    uint16
	}
	AdminAPI struct {
		Token string
	}
	RabbitMQ struct {
		URL       string
		Consumers struct {
			DefaultCount int `yaml:"defaultCount"`
		}
		Topology RabbitMQTopologyConfig
	}
	Content struct {
		DefaultLang string
		Files       map[string]string
	}
	Cv struct {
		CodeHashKey string
		TokenTTL    time.Duration
		Files       map[string]string `yaml:"files"`
	}
	Captcha struct {
		TtlMinutes int `yaml:"ttlMinutes"`
	}
}

func LoadConfig() (*Config, error) {
	type yamlConfig struct {
		Server struct {
			GRPCPort string `yaml:"grpcPort"`
			HTTPPort string `yaml:"httpPort"`
		} `yaml:"server"`
		Infrastructure struct {
			Retry struct {
				MaxAttempts  int `yaml:"maxAttempts"`
				DelaySeconds int `yaml:"delaySeconds"`
			} `yaml:"retry"`
		} `yaml:"infrastructure"`
		Redis struct {
			URL string `yaml:"url"`
		} `yaml:"redis"`
		Postgres struct {
			Host     string `yaml:"host"`
			Port     uint16 `yaml:"port"`
			Database string `yaml:"database"`
			User     string `yaml:"user"`
			Password string `yaml:"password"`
			SSLMode  string `yaml:"sslMode"`
		} `yaml:"postgres"`
		AdminAPI struct {
			Token string `yaml:"token"`
		} `yaml:"adminApi"`
		RabbitMQ struct {
			URL       string `yaml:"url"`
			Consumers struct {
				DefaultCount int `yaml:"defaultCount"`
			} `yaml:"consumers"`
			Topology RabbitMQTopologyConfig `yaml:"topology"`
		} `yaml:"rabbitmq"`
		Content struct {
			DefaultLang string            `yaml:"defaultLang"`
			Files       map[string]string `yaml:"files"`
		} `yaml:"content"`
		Cv struct {
			CodeHashKey string            `yaml:"codeHashKey"`
			TokenTTL    int               `yaml:"tokenTTLSeconds"`
			Files       map[string]string `yaml:"files"`
		} `yaml:"cv"`
		Captcha struct {
			TtlMinutes int `yaml:"ttlMinutes"`
		} `yaml:"captcha"`
	}

	env := os.Getenv("APP_ENV")
	if env != "production" {
		env = "local"
	}
	configPath := filepath.Join("config", env, "config.yml")
	log.Printf("INFO: loading configuration from %s", configPath)

	f, err := os.Open(configPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var yc yamlConfig
	if err := yaml.NewDecoder(f).Decode(&yc); err != nil {
		return nil, err
	}

	cfg := &Config{}
	cfg.Server.GRPCPort = yc.Server.GRPCPort
	cfg.Server.HTTPPort = yc.Server.HTTPPort
	cfg.Infrastructure.Retry.MaxAttempts = yc.Infrastructure.Retry.MaxAttempts
	cfg.Infrastructure.Retry.DelaySeconds = time.Duration(yc.Infrastructure.Retry.DelaySeconds) * time.Second
	cfg.Redis.URL = yc.Redis.URL
	cfg.Postgres.Host = yc.Postgres.Host
	cfg.Postgres.Port = yc.Postgres.Port
	cfg.Postgres.Database = yc.Postgres.Database
	cfg.Postgres.User = yc.Postgres.User
	cfg.Postgres.Password = yc.Postgres.Password
	cfg.Postgres.SSLMode = yc.Postgres.SSLMode
	cfg.AdminAPI.Token = yc.AdminAPI.Token
	cfg.RabbitMQ.URL = yc.RabbitMQ.URL
	cfg.RabbitMQ.Consumers = yc.RabbitMQ.Consumers
	cfg.RabbitMQ.Topology = yc.RabbitMQ.Topology
	cfg.Content.DefaultLang = yc.Content.DefaultLang
	cfg.Content.Files = yc.Content.Files
	cfg.Cv.CodeHashKey = yc.Cv.CodeHashKey
	cfg.Cv.TokenTTL = time.Duration(yc.Cv.TokenTTL) * time.Second
	cfg.Cv.Files = yc.Cv.Files
	cfg.Captcha.TtlMinutes = yc.Captcha.TtlMinutes

	overrideFromEnv("REDIS_URL", &cfg.Redis.URL)
	overrideFromEnv("RABBITMQ_URL", &cfg.RabbitMQ.URL)
	overrideFromEnv("PGHOST", &cfg.Postgres.Host)
	overrideFromEnv("PGDATABASE", &cfg.Postgres.Database)
	overrideFromEnv("PGUSER", &cfg.Postgres.User)
	overrideFromEnv("PGSSLMODE", &cfg.Postgres.SSLMode)
	overrideFromEnv("PGPASSWORD", &cfg.Postgres.Password)
	overrideFromEnv("CONTENT_ADMIN_API_TOKEN", &cfg.AdminAPI.Token)
	overrideFromEnv("CV_CODE_HMAC_KEY", &cfg.Cv.CodeHashKey)

	return cfg, nil
}

func overrideFromEnv(envKey string, configValue *string) {
	if value, exists := os.LookupEnv(envKey); exists && value != "" {
		*configValue = value
	}
}
