package domain

import (
	"regexp"
	"strings"
)

const (
	tokenPrefix = "tdm_"
	tokenLength = 40
)

var (
	release = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,31}$`)
	uuid    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

type Holder struct {
	ID                     string
	Organization           string
	OrganizationName       string
	OrganizationExternalID string
	Member                 string
	Email                  string
	Name                   string
	ExternalID             string
	Path                   string
	Key                    string
	AccountUUID            string
}

func (h Holder) Label() string {
	return PrincipalUser + ":" + h.Member
}

func (h Holder) Delegated() bool {
	return h.Key != ""
}

type Credential struct {
	Secret      string
	IP          string
	Agent       string
	AccountUUID string
}

func ParseUUID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if uuid.MatchString(value) {
		return value
	}
	return ""
}

type Versions struct {
	Plugin string
	Client string
}

func IsToken(secret string) bool {
	rest, found := strings.CutPrefix(secret, tokenPrefix)
	return found && len(rest) == tokenLength && base62(rest)
}

func MintToken() string {
	return tokenPrefix + Random(tokenLength)
}

func ParseAgent(agent string) Versions {
	var versions Versions
	for _, product := range strings.Fields(agent) {
		name, version, _ := strings.Cut(product, "/")
		if !release.MatchString(version) {
			continue
		}
		switch name {
		case "tandem-plugin":
			versions.Plugin = version
		case "claude-code":
			versions.Client = version
		}
	}
	return versions
}
