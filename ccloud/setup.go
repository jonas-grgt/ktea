package ccloud

import "github.com/jonas-grgt/ktea/config"

// Setup is what the user chose for a Confluent Cloud cluster.
type Setup struct {
	Env     Environment
	Cluster KafkaCluster
	// Name of the cluster in ktea
	Name  string
	Color string
	// SchemaRegistry to configure, nil to skip it
	SchemaRegistry *SchemaRegistry
	// Description of the created API keys
	Description string
}

// Saved is the outcome of Save.
type Saved struct {
	Registered config.ClusterRegisteredMsg
	// SchemaRegistryErr is why the Schema Registry was skipped, if it was
	SchemaRegistryErr error
}

// Save creates the API keys and registers the cluster.
//
// Nothing is registered when the Kafka API key can not be created. When only the
// Schema Registry API key can not be created, the cluster is registered without it.
// An existing cluster with the same name is updated, keeping its Kafka Connect clusters.
func Save(cli CLI, s Setup, cfg *config.Config) (Saved, error) {
	key, err := cli.CreateAPIKey(s.Env.ID, s.Cluster.ID, s.Description)
	if err != nil {
		return Saved{}, err
	}

	details := config.RegistrationDetails{
		Name:       s.Name,
		Color:      s.Color,
		Host:       s.Cluster.BootstrapServer(),
		AuthMethod: config.AuthMethodSASLPlaintext,
		Username:   key.Key,
		Password:   key.Secret,
		TLSConfig:  config.TLSConfig{Enable: true},
	}

	var saved Saved
	if s.SchemaRegistry != nil {
		srKey, err := cli.CreateAPIKey(s.Env.ID, s.SchemaRegistry.ID, s.Description)
		if err != nil {
			saved.SchemaRegistryErr = err
		} else {
			details.SchemaRegistry = &config.SchemaRegistryDetails{
				Url:      s.SchemaRegistry.EndpointURL,
				Username: srKey.Key,
				Password: srKey.Secret,
			}
		}
	}

	if existing := cfg.FindClusterByName(s.Name); existing != nil {
		for _, kc := range existing.KafkaConnectClusters {
			details.KafkaConnectClusters = append(details.KafkaConnectClusters, config.KafkaConnectClusterDetails{
				Name:     kc.Name,
				Url:      kc.Url,
				Username: kc.Username,
				Password: kc.Password,
			})
		}
	}

	saved.Registered = cfg.RegisterCluster(details).(config.ClusterRegisteredMsg)
	return saved, nil
}
