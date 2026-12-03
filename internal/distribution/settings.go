package distribution

import (
	"strings"
)

// Field is one setting and where its value came from.
type Field struct {
	Value  string `json:"value"`
	Source string `json:"source"`
}

// Resolved is the effective distribution configuration.
// Environment values win over the database. The token is never serialized.
type Resolved struct {
	DistributionURL Field
	ManifestURL     Field
	Channel         Field
	Image           Field
	Insecure        bool
	InsecureSource  string
	Token           string
	TokenSource     string
	CAFile          string
}

// Env is the process configuration that overrides the database.
type Env struct {
	DistributionURL string
	ManifestURL     string
	Channel         string
	Image           string
	Insecure        bool
	InsecureSet     bool
	Token           string
	CAFile          string
}

// DB is the instance settings an administrator saved.
type DB struct {
	DistributionURL string
	ManifestURL     string
	Channel         string
	Image           string
	Insecure        bool
	Token           string
}

// Resolve applies environment precedence and fills the manifest URL from the distribution URL.
func Resolve(env Env, db DB) Resolved {
	out := Resolved{CAFile: env.CAFile}
	out.DistributionURL = prefer(env.DistributionURL, db.DistributionURL)
	out.Channel = prefer(env.Channel, db.Channel)
	if out.Channel.Value == "" {
		out.Channel = Field{Value: "stable", Source: "default"}
	}
	if out.Channel.Value != "stable" && out.Channel.Value != "beta" {
		out.Channel = Field{Value: "stable", Source: "default"}
	}
	out.Image = prefer(env.Image, db.Image)
	out.ManifestURL = prefer(env.ManifestURL, db.ManifestURL)
	if out.ManifestURL.Value == "" && out.DistributionURL.Value != "" {
		base := strings.TrimRight(out.DistributionURL.Value, "/")
		out.ManifestURL = Field{Value: base + "/" + out.Channel.Value + "/manifest.json", Source: "derived"}
	}
	if env.InsecureSet {
		out.Insecure = env.Insecure
		out.InsecureSource = "environment"
	} else if db.Insecure {
		out.Insecure = true
		out.InsecureSource = "database"
	} else {
		out.InsecureSource = "default"
	}
	if env.Token != "" {
		out.Token = env.Token
		out.TokenSource = "environment"
	} else if db.Token != "" {
		out.Token = db.Token
		out.TokenSource = "database"
	}
	return out
}

func prefer(envValue, dbValue string) Field {
	if strings.TrimSpace(envValue) != "" {
		return Field{Value: strings.TrimSpace(envValue), Source: "environment"}
	}
	if strings.TrimSpace(dbValue) != "" {
		return Field{Value: strings.TrimSpace(dbValue), Source: "database"}
	}
	return Field{Source: "default"}
}

// Managed reports whether an administrator cannot change the field.
func (r Resolved) Managed(name string) bool {
	switch name {
	case "distribution_url":
		return r.DistributionURL.Source == "environment"
	case "manifest_url":
		return r.ManifestURL.Source == "environment"
	case "channel":
		return r.Channel.Source == "environment"
	case "image":
		return r.Image.Source == "environment"
	case "insecure":
		return r.InsecureSource == "environment"
	case "token":
		return r.TokenSource == "environment"
	default:
		return false
	}
}
