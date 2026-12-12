package internal

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type (
	// Config represents the configuration for the application.
	// It contains environment variables, database configuration, mail configuration, and GenAI configuration.
	Config struct {
		Secret   string
		App      *URI
		Web      *URI
		Database *Database
		Mail     *Mail
		Auth     *Auth
		User     *User
		Finance  *Finance
		Receipt  *Receipt
		Loki     *Connection
		Redis    *Redis
		Storage  *Storage
		GenAI    *GenAI
	}

	// Database represents the database configuration.
	// It holds the database name and connection configuration.
	Database struct {
		Name       string
		Connection *Connection
	}

	// Mail represents the SMTP mail client configuration.
	// It holds the connection information and the sender email address.
	Mail struct {
		Sender     string
		Connection *Connection
	}

	Redis struct {
		Connection  *Connection
		Concurrency int
	}

	// Storage represents the S3-compatible object storage (SeaweedFS) configuration.
	Storage struct {
		Scheme     string
		Hostname   string
		Port       int
		AccessKey  string
		SecretKey  string
		Region     string
		Bucket     string
		UserBucket string
	}

	// GenAI represents the Google GenAI configuration.
	// It holds the API key, enterprise backend flag, project ID, and region location.
	GenAI struct {
		APIKey        string
		UseEnterprise bool
		Project       string
		Location      string
	}

	// Connection represents the connection configuration for local or 3rd party service.
	Connection struct {
		Hostname string
		Port     int
		Username string
		Password string
	}

	// URI represents the Uniform Resource Identifier configuration.
	// It holds the scheme, hostname, and port for a service.
	URI struct {
		Scheme   string
		Hostname string
		Port     int
	}

	// Auth represents the authentication configuration, including a secret and a URI for the authentication service.
	Auth struct {
		Secret string
		*URI
	}

	User struct {
		*URI
	}

	Finance struct {
		*URI
	}

	Receipt struct {
		*URI
	}
)

// CreateConfig loads the configuration from the environment and creates an instance of config.
func CreateConfig() (*Config, error) {
	if err := godotenv.Load(); err != nil {
		return nil, err
	}

	return &Config{
		Secret: os.Getenv("APP_SECRET"),
		App:    uri("APP"),
		Auth: &Auth{
			Secret: os.Getenv("AUTH_SERVICE_SECRET"),
			URI:    uri("AUTH_SERVICE"),
		},
		User: &User{
			URI: uri("USER_SERVICE"),
		},
		Finance: &Finance{
			URI: uri("FINANCE_SERVICE"),
		},
		Receipt: &Receipt{
			URI: uri("RECEIPT_SERVICE"),
		},
		Web: uri("WEB_APPLICATION"),
		Database: &Database{
			Name: os.Getenv("DATABASE_NAME"),
			Connection: &Connection{
				Hostname: os.Getenv("DATABASE_HOSTNAME"),
				Port:     port(os.Getenv("DATABASE_PORT")),
				Username: os.Getenv("DATABASE_USERNAME"),
				Password: os.Getenv("DATABASE_PASSWORD"),
			},
		},
		Mail: &Mail{
			Sender: os.Getenv("MAIL_SENDER"),
			Connection: &Connection{
				Hostname: os.Getenv("MAIL_HOSTNAME"),
				Port:     port(os.Getenv("MAIL_PORT")),
				Username: os.Getenv("MAIL_USERNAME"),
				Password: os.Getenv("MAIL_PASSWORD"),
			},
		},
		Loki: &Connection{
			Hostname: os.Getenv("LOKI_HOSTNAME"),
			Port:     port(os.Getenv("LOKI_PORT")),
			Username: os.Getenv("LOKI_USERNAME"),
			Password: os.Getenv("LOKI_PASSWORD"),
		},
		Redis: &Redis{
			Connection: &Connection{
				Hostname: os.Getenv("REDIS_HOSTNAME"),
				Port:     port(os.Getenv("REDIS_PORT")),
				Username: os.Getenv("REDIS_USERNAME"),
				Password: os.Getenv("REDIS_PASSWORD"),
			},
			Concurrency: 10,
		},
		Storage: &Storage{
			Scheme:     envDefault("STORAGE_SCHEME", "http"),
			Hostname:   os.Getenv("STORAGE_HOSTNAME"),
			Port:       port(os.Getenv("STORAGE_PORT")),
			AccessKey:  os.Getenv("STORAGE_ACCESS_KEY"),
			SecretKey:  os.Getenv("STORAGE_SECRET_KEY"),
			Region:     envDefault("STORAGE_REGION", "us-east-1"),
			Bucket:     envDefault("STORAGE_BUCKET", "receipts"),
			UserBucket: envDefault("STORAGE_USER_BUCKET", "users"),
		},
		GenAI: &GenAI{
			APIKey:        os.Getenv("GOOGLE_API_KEY"),
			UseEnterprise: boolean(os.Getenv("GOOGLE_GENAI_USE_ENTERPRISE")),
			Project:       os.Getenv("GOOGLE_CLOUD_PROJECT"),
			Location:      os.Getenv("GOOGLE_CLOUD_LOCATION"),
		},
	}, nil
}

// WithBucket returns a shallow copy of Storage configured for the given bucket.
func (s *Storage) WithBucket(bucket string) *Storage {
	if s == nil {
		return &Storage{Bucket: bucket}
	}

	cp := *s
	cp.Bucket = bucket
	return &cp
}

// port is a helper method that converts a string to an integer.
// It returns 0 if the string is empty or cannot be converted.
func port(s string) int {
	if s == "" {
		return 0
	}

	i, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}

	return i
}

// boolean is a helper method that converts a string to a boolean.
// It returns false if the string is empty or cannot be converted.
func boolean(s string) bool {
	if s == "" {
		return false
	}

	b, err := strconv.ParseBool(s)
	if err != nil {
		return false
	}

	return b
}

// uri is a helper method that creates a URI from environment variables with a given prefix.
func uri(prefix string) *URI {
	return &URI{
		Scheme:   os.Getenv(prefix + "_SCHEME"),
		Hostname: os.Getenv(prefix + "_HOSTNAME"),
		Port:     port(os.Getenv(prefix + "_PORT")),
	}
}

// envDefault returns the value of an environment variable, or fallback if unset or empty.
func envDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}
