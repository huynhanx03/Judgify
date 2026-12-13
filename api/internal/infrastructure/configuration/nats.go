package configuration

import "time"

// NATS configures the shared JetStream connection and pre-provisioned resources.
// Runtime processes bind to streams and durable consumers; they never create
// broker resources while starting.
type NATS struct {
	URLs           []string      `mapstructure:"urls"`
	Name           string        `mapstructure:"name"`
	Token          string        `mapstructure:"token"`
	Credentials    string        `mapstructure:"credentials_file"`
	TLS            bool          `mapstructure:"tls"`
	RootCAFile     string        `mapstructure:"root_ca_file"`
	ClientCertFile string        `mapstructure:"client_cert_file"`
	ClientKeyFile  string        `mapstructure:"client_key_file"`
	ConnectTimeout time.Duration `mapstructure:"connect_timeout"`
	ReconnectWait  time.Duration `mapstructure:"reconnect_wait"`
	MaxReconnects  int           `mapstructure:"max_reconnects"`
	Jobs           NATSConsumer  `mapstructure:"jobs"`
	Events         NATSConsumer  `mapstructure:"events"`
	Parking        NATSParking   `mapstructure:"parking"`
}

// NATSConsumer defines a bounded pull consumer provisioned by infrastructure.
type NATSConsumer struct {
	Stream           string        `mapstructure:"stream"`
	Subject          string        `mapstructure:"subject"`
	Durable          string        `mapstructure:"durable"`
	Workers          int           `mapstructure:"workers"`
	QueueCapacity    int           `mapstructure:"queue_capacity"`
	BatchSize        int           `mapstructure:"batch_size"`
	MaxBytes         int           `mapstructure:"max_bytes"`
	FetchWait        time.Duration `mapstructure:"fetch_wait"`
	BatchWait        time.Duration `mapstructure:"batch_wait"`
	AckWait          time.Duration `mapstructure:"ack_wait"`
	RetryDelay       time.Duration `mapstructure:"retry_delay"`
	ProgressInterval time.Duration `mapstructure:"progress_interval"`
}

// NATSParking identifies the separately retained parking stream and subject.
type NATSParking struct {
	Stream      string `mapstructure:"stream"`
	Subject     string `mapstructure:"subject"`
	JobsSubject string `mapstructure:"jobs_subject"`
}
