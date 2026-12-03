package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	jwtmiddleware "github.com/auth0/go-jwt-middleware/v3"
	"github.com/auth0/go-jwt-middleware/v3/jwks"
	"github.com/auth0/go-jwt-middleware/v3/validator"
)

// ClientInterface interface that we will implement and mock
type ClientInterface interface {
	Authenticate(req *http.Request) *TokenData
}

// Client holds the state of the Auth Client
type Client struct {
	authSecret     string
	tokenValidator *validator.Validator
}

// CustomClaims contains custom data we want from the token.
type CustomClaims struct {
	Scope    string   `json:"scope"`
	Roles    []string `json:"http://your-loops.com/roles"`
	IsServer bool     `json:"isServer"`
}

func (c CustomClaims) Validate(_ context.Context) error {
	return nil
}

// defaultKeyFuncProvider provides a JWKS key function with optional custom CA.
// It gets the keys from the AUTH0_URL (issuer) environment variable.
// If SSL_CUSTOM_CA_KEY is set, it uses that CA for HTTPS requests.
func defaultKeyFuncProvider() func(context.Context) (interface{}, error) {
	issuerURL, err := url.Parse(os.Getenv("AUTH0_URL") + "/")
	if err != nil {
		panic(err)
	}
	if os.Getenv("SSL_CUSTOM_CA_KEY") != "" {
		log.Print("Using a custom Root CA: ", os.Getenv("SSL_CUSTOM_CA_KEY"))
		customClient := customHttpsClient(os.Getenv("SSL_CUSTOM_CA_KEY"))
		provider, err := jwks.NewCachingProvider(
			jwks.WithIssuerURL(issuerURL),
			jwks.WithCacheTTL(5*time.Minute),
			jwks.WithCustomClient(customClient),
		)
		if err != nil {
			panic(err)
		}
		return provider.KeyFunc
	}
	provider, err := jwks.NewCachingProvider(
		jwks.WithIssuerURL(issuerURL),
		jwks.WithCacheTTL(5*time.Minute),
	)
	if err != nil {
		panic(err)
	}
	return provider.KeyFunc
}

func customHttpsClient(pem string) *http.Client {
	client := &http.Client{Timeout: 30 * time.Second}
	certPool := x509.NewCertPool()
	certPool.AppendCertsFromPEM([]byte(pem))

	client.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs: certPool,
		},
	}
	return client
}

func setupAuth0() *validator.Validator {
	//target audience is used to verify the token was issued for a specific domain or url.
	//by default it will be empty but we would (in the future) use this to authorize or deny access to some urls
	targetAudience := []string{}
	if value, present := os.LookupEnv("AUTH0_AUDIENCE"); present {
		targetAudience = []string{value}
	}
	issuerURL, err := url.Parse(os.Getenv("AUTH0_URL") + "/")
	if err != nil {
		log.Fatalf("Failed to parse the issuer url: %v", err)
	}

	jwtValidator, err := validator.New(
		validator.WithKeyFunc(defaultKeyFuncProvider()),
		validator.WithAlgorithm(validator.RS256),
		validator.WithIssuer(issuerURL.String()),
		validator.WithAudiences(targetAudience),
		validator.WithCustomClaims(func() *CustomClaims {
			return &CustomClaims{}
		}),
		validator.WithAllowedClockSkew(time.Minute),
	)
	if err != nil {
		log.Fatalf("Failed to set up the jwt validator")
	}

	return jwtValidator
}

// NewClient creates a new Auth Client
func NewClient(authSecret string) (*Client, error) {

	v := setupAuth0()

	return &Client{
		authSecret:     authSecret,
		tokenValidator: v,
	}, nil
}

// Authenticate the incomming request using either the x-tidepool-session token or the authorization Bearer token provided by OAuth
func (client *Client) Authenticate(req *http.Request) *TokenData {
	if sessionToken := req.Header.Get(TP_SESSION_TOKEN); sessionToken != "" {
		tokenData, err := unpackSessionTokenAndVerify(sessionToken, client.authSecret)
		//More validations?
		if err != nil {
			log.Print("Error decoding tidepool session token")
		} else {
			return tokenData
		}

	}
	// Defaults to the auth bearer token when the tidepool token is not provided or invalid
	var parsedToken *validator.ValidatedClaims
	if rawToken, err := jwtmiddleware.AuthHeaderTokenExtractor(req); err != nil {
		log.Print("Error decoding bearer token")
		return nil
	} else if t, err := client.tokenValidator.ValidateToken(req.Context(), rawToken.Token); err != nil {
		log.Print("Error decoding bearer token")
		return nil
	} else {
		parsedToken = t.(*validator.ValidatedClaims)
	}
	uid := strings.Split(parsedToken.RegisteredClaims.Subject, "|")[1]
	customClaims := parsedToken.CustomClaims.(*CustomClaims)
	return &TokenData{UserId: uid, IsServer: customClaims.IsServer, Role: customClaims.Roles[0]}
}
