package kubeconfig

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Cluster is an EKS cluster to write into a kubeconfig, authenticated with
// `aws --profile <Profile> eks get-token`.
type Cluster struct {
	ARN      string // cluster and user entry name, as aws eks update-kubeconfig uses
	Name     string // EKS cluster name
	Region   string
	Endpoint string
	CAData   string // base64 certificate-authority-data
	Profile  string
	Context  string // context name; ARN when empty
}

// The structs below are encoded with keys in kubectl's (alphabetical) order.
type clusterEntry struct {
	Cluster struct {
		CAData string `yaml:"certificate-authority-data"`
		Server string `yaml:"server"`
	} `yaml:"cluster"`
	Name string `yaml:"name"`
}

type contextEntry struct {
	Context struct {
		Cluster string `yaml:"cluster"`
		User    string `yaml:"user"`
	} `yaml:"context"`
	Name string `yaml:"name"`
}

type userEntry struct {
	Name string `yaml:"name"`
	User struct {
		Exec struct {
			APIVersion         string   `yaml:"apiVersion"`
			Args               []string `yaml:"args"`
			Command            string   `yaml:"command"`
			InteractiveMode    string   `yaml:"interactiveMode"`
			ProvideClusterInfo bool     `yaml:"provideClusterInfo"`
		} `yaml:"exec"`
	} `yaml:"user"`
}

const emptyConfig = "apiVersion: v1\nclusters: []\ncontexts: []\ncurrent-context: \"\"\nkind: Config\npreferences: {}\nusers: []\n"

// Upsert adds c to the kubeconfig data (empty data starts a new file),
// replacing a cluster, user or context entry of the same name. With use,
// current-context is set to the new context. It returns the context name.
func Upsert(data []byte, c Cluster, use bool) ([]byte, string, error) {
	if len(data) == 0 {
		data = []byte(emptyConfig)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, "", fmt.Errorf("parsing kubeconfig: %w", err)
	}
	if len(doc.Content) == 0 {
		if err := yaml.Unmarshal([]byte(emptyConfig), &doc); err != nil {
			return nil, "", err
		}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, "", fmt.Errorf("parsing kubeconfig: top level is not a mapping")
	}

	ctxName := c.Context
	if ctxName == "" {
		ctxName = c.ARN
	}

	var ce clusterEntry
	ce.Name = c.ARN
	ce.Cluster.Server = c.Endpoint
	ce.Cluster.CAData = c.CAData

	var ue userEntry
	ue.Name = c.ARN
	ue.User.Exec.APIVersion = "client.authentication.k8s.io/v1beta1"
	ue.User.Exec.Command = "aws"
	ue.User.Exec.Args = []string{"--profile", c.Profile, "--region", c.Region, "eks", "get-token", "--cluster-name", c.Name, "--output", "json"}
	ue.User.Exec.InteractiveMode = "IfAvailable"

	var xe contextEntry
	xe.Name = ctxName
	xe.Context.Cluster = c.ARN
	xe.Context.User = c.ARN

	for _, e := range []struct {
		key, name string
		v         any
	}{{"clusters", c.ARN, ce}, {"users", c.ARN, ue}, {"contexts", ctxName, xe}} {
		if err := upsertNamed(root, e.key, e.name, e.v); err != nil {
			return nil, "", err
		}
	}
	if use {
		setScalar(root, "current-context", ctxName)
	}
	out, err := encode(&doc)
	return out, ctxName, err
}

// Has reports whether the kubeconfig already has a cluster entry named arn
// or one whose server is endpoint.
func Has(data []byte, arn, endpoint string) bool {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return false
	}
	clusters := mapGet(doc.Content[0], "clusters")
	if clusters == nil || clusters.Kind != yaml.SequenceNode {
		return false
	}
	for _, c := range clusters.Content {
		if scalar(mapGet(c, "name")) == arn {
			return true
		}
		if endpoint != "" && scalar(mapGet(mapGet(c, "cluster"), "server")) == endpoint {
			return true
		}
	}
	return false
}

func upsertNamed(root *yaml.Node, key, name string, v any) error {
	var item yaml.Node
	if err := item.Encode(v); err != nil {
		return err
	}
	seq := mapGet(root, key)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		mapDelete(root, key)
		root.Content = append(root.Content, str(key), seq)
	}
	seq.Style = 0 // "[]" becomes a block list once it has items
	for i, existing := range seq.Content {
		if scalar(mapGet(existing, "name")) == name {
			seq.Content[i] = &item
			return nil
		}
	}
	seq.Content = append(seq.Content, &item)
	return nil
}

func setScalar(m *yaml.Node, key, value string) {
	if n := mapGet(m, key); n != nil {
		*n = *str(value)
		return
	}
	m.Content = append(m.Content, str(key), str(value))
}
