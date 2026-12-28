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
	Registry        Field
	APTURL          Field
	APTDistribution Field
	APTComponent    Field
	APTKeyURL       Field
	APTFingerprint  Field
	APTPackage      Field
	Insecure        bool
	InsecureSource  string
	Token           string
	TokenSource     string
	CAFile          string
	PublicCatalog   Field
}

// Env is the process configuration that overrides the database.
type Env struct {
	DistributionURL  string
	ManifestURL      string
	Channel          string
	Image            string
	Registry         string
	APTURL           string
	APTDistribution  string
	APTComponent     string
	APTKeyURL        string
	APTFingerprint   string
	APTPackage       string
	Insecure         bool
	InsecureSet      bool
	Token            string
	CAFile           string
	PublicCatalog    string
	PublicCatalogSet bool
}

// DB is the instance settings an administrator saved.
type DB struct {
	DistributionURL string
	ManifestURL     string
	Channel         string
	Image           string
	Registry        string
	APTURL          string
	APTDistribution string
	APTComponent    string
	APTKeyURL       string
	APTFingerprint  string
	APTPackage      string
	Insecure        bool
	Token           string
	PublicCatalog   string
}

// Resolve applies environment precedence and fills the manifest URL from the distribution URL.
func Resolve(env Env, db DB) Resolved {
	out := Resolved{CAFile: env.CAFile}
	out.DistributionURL = prefer(env.DistributionURL, db.DistributionURL)
	out.Channel = prefer(env.Channel, db.Channel)
	if out.Channel.Value == "" {
		out.Channel = Field{Value: "stable", Source: "default"}
	}
	if !ValidChannel(out.Channel.Value) {
		out.Channel = Field{Value: "stable", Source: "default"}
	}
	out.Image = prefer(env.Image, db.Image)
	out.Registry = prefer(env.Registry, db.Registry)
	out.APTURL = prefer(env.APTURL, db.APTURL)
	out.APTDistribution = prefer(env.APTDistribution, db.APTDistribution)
	out.APTComponent = prefer(env.APTComponent, db.APTComponent)
	if out.APTComponent.Value == "" {
		out.APTComponent = Field{Value: "main", Source: "default"}
	}
	out.APTKeyURL = prefer(env.APTKeyURL, db.APTKeyURL)
	out.APTFingerprint = prefer(env.APTFingerprint, db.APTFingerprint)
	out.APTPackage = prefer(env.APTPackage, db.APTPackage)
	if out.APTPackage.Value == "" {
		out.APTPackage = Field{Value: "aproximity-runner", Source: "default"}
	}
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
	if env.PublicCatalogSet {
		out.PublicCatalog = Field{Value: publicCatalogValue(env.PublicCatalog), Source: "environment"}
	} else if strings.TrimSpace(db.PublicCatalog) != "" {
		out.PublicCatalog = Field{Value: publicCatalogValue(db.PublicCatalog), Source: "database"}
	} else {
		out.PublicCatalog = Field{Value: "on", Source: "default"}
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
	case "registry", "apt_url", "apt_distribution", "apt_component", "apt_key_url", "apt_fingerprint", "apt_package":
		return r.field(name).Source == "environment"
	case "insecure":
		return r.InsecureSource == "environment"
	case "token":
		return r.TokenSource == "environment"
	case "public_catalog":
		return r.PublicCatalog.Source == "environment"
	default:
		return false
	}
}

func (r Resolved) field(name string) Field {
	switch name {
	case "registry":
		return r.Registry
	case "apt_url":
		return r.APTURL
	case "apt_distribution":
		return r.APTDistribution
	case "apt_component":
		return r.APTComponent
	case "apt_key_url":
		return r.APTKeyURL
	case "apt_fingerprint":
		return r.APTFingerprint
	case "apt_package":
		return r.APTPackage
	default:
		return Field{}
	}
}

// ValidChannel reports whether the release channel is one the product publishes.
// beta remains accepted. testing is the channel name used for pre-release builds.
func ValidChannel(value string) bool {
	switch value {
	case "stable", "beta", "testing":
		return true
	default:
		return false
	}
}
