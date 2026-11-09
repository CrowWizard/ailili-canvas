package service

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/golang-jwt/jwt/v5"
)

const (
	MediaPurposeBrowser  = "browser"
	MediaPurposeUpstream = "upstream"
	mediaTicketIssuer    = "canvas-media"
)

var (
	ErrMediaForbidden      = errors.New("media access forbidden")
	ErrMediaTicketExpired  = errors.New("media ticket expired")
	ErrMediaAuthentication = errors.New("media authentication required")
)

type StorageMediaAccess struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt"`
}

// StorageObjectMetadata is the API view; legacy public_url is never serialized.
type StorageObjectMetadata struct {
	model.StorageObject
	StorageMediaAccess
}

type mediaAccessClaims struct {
	ObjectID    string `json:"objectId"`
	Purpose     string `json:"purpose"`
	SessionHash string `json:"sessionHash,omitempty"`
	jwt.RegisteredClaims
}

func activeMediaUser(id string) (model.AuthUser, error) {
	user, ok, err := repository.GetUserByID(id)
	if err != nil {
		return model.AuthUser{}, err
	}
	if !ok || (user.Status != "" && user.Status != model.UserStatusActive) || (user.Role != model.UserRoleUser && user.Role != model.UserRoleAdmin) {
		return model.AuthUser{}, ErrMediaForbidden
	}
	return model.PublicUser(user), nil
}

// ReadableStorageObject is the common ACL boundary for media consumers.
func ReadableStorageObject(ctx context.Context, id string) (model.StorageObject, error) {
	auth, ok := UserFromContext(ctx)
	if !ok || auth.ID == "" {
		return model.StorageObject{}, ErrMediaAuthentication
	}
	user, err := activeMediaUser(auth.ID)
	if err != nil {
		return model.StorageObject{}, err
	}
	object, err := repository.GetStorageObject(id)
	if err != nil || object.DeletedAt != "" {
		return model.StorageObject{}, ErrMediaForbidden
	}
	if object.CreatedBy != user.ID && user.Role != model.UserRoleAdmin {
		published, err := repository.StorageObjectPublishedInCatalog(storageObjectIdentityURLs(object))
		if err != nil {
			return model.StorageObject{}, err
		}
		if !published {
			return model.StorageObject{}, ErrMediaForbidden
		}
	}
	object.PublicURL = publicStorageObjectURL(object)
	return object, nil
}

func storageObjectIdentityURLs(object model.StorageObject) []string {
	stable := publicStorageObjectURL(object)
	values := []string{stable, "server:" + object.ID}
	if base := strings.TrimRight(config.Cfg.PublicBaseURL, "/"); base != "" {
		values = append(values, base+stable, base+"/media/files/"+url.PathEscape(object.ID)+"/content")
	}
	if base := strings.TrimRight(config.Cfg.StoragePublicURL, "/"); base != "" {
		values = append(values, base+"/"+strings.TrimLeft(object.ObjectKey, "/"), base+"/"+strings.TrimLeft((&url.URL{Path: object.ObjectKey}).EscapedPath(), "/"))
	}
	if endpoint, err := s3ObjectURL(serverStorageProvider(), object.ObjectKey); err == nil {
		values = append(values, endpoint.String())
	}
	return values
}

func StorageObjectMetadataForUser(ctx context.Context, id string) (StorageObjectMetadata, error) {
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		return StorageObjectMetadata{}, err
	}
	access, err := issueStorageObjectAccess(ctx, object.ID, MediaPurposeBrowser, time.Now())
	return StorageObjectMetadata{StorageObject: object, StorageMediaAccess: access}, err
}

func IssueStorageObjectAccess(ctx context.Context, id string, purpose string) (StorageMediaAccess, error) {
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		return StorageMediaAccess{}, err
	}
	return issueStorageObjectAccess(ctx, object.ID, purpose, time.Now())
}

func issueStorageObjectAccess(ctx context.Context, id, purpose string, current time.Time) (StorageMediaAccess, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" {
		return StorageMediaAccess{}, ErrMediaAuthentication
	}
	var ttl int
	var target string
	claims := mediaAccessClaims{ObjectID: id, Purpose: purpose}
	switch purpose {
	case MediaPurposeBrowser:
		claims.SessionHash, _ = ctx.Value(mediaSessionContextKey{}).(string)
		if claims.SessionHash == "" {
			return StorageMediaAccess{}, ErrMediaForbidden
		}
		ttl = config.Cfg.MediaBrowserTTLSeconds
		if ttl == 0 {
			ttl = 1800
		}
		target = "/api/files/" + url.PathEscape(id) + "/content"
	case MediaPurposeUpstream:
		ttl = config.Cfg.MediaUpstreamTTLSeconds
		if ttl == 0 {
			ttl = 7200
		}
		base, err := url.Parse(strings.TrimRight(config.Cfg.PublicBaseURL, "/"))
		if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
			return StorageMediaAccess{}, errors.New("PUBLIC_BASE_URL must be an absolute application URL")
		}
		target = base.String() + "/media/files/" + url.PathEscape(id) + "/content"
	default:
		return StorageMediaAccess{}, ErrMediaForbidden
	}
	if ttl < 1 || (purpose == MediaPurposeBrowser && ttl > 86400) || ttl > 604800 {
		return StorageMediaAccess{}, ErrMediaForbidden
	}
	expires := current.Add(time.Duration(ttl) * time.Second).UTC().Truncate(time.Second)
	claims.RegisteredClaims = jwt.RegisteredClaims{Issuer: mediaTicketIssuer, Subject: user.ID, ExpiresAt: jwt.NewNumericDate(expires), IssuedAt: jwt.NewNumericDate(current)}
	ticket, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
	if err != nil {
		return StorageMediaAccess{}, err
	}
	return StorageMediaAccess{URL: target + "?ticket=" + url.QueryEscape(ticket), ExpiresAt: expires.Format(time.RFC3339)}, nil
}

func parseMediaAccessTicket(text, id, purpose string, current time.Time) (mediaAccessClaims, error) {
	claims := mediaAccessClaims{}
	token, err := jwt.ParseWithClaims(text, &claims, func(_ *jwt.Token) (any, error) {
		return []byte(config.Cfg.JWTSecret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithoutClaimsValidation())
	if err != nil || token == nil || !token.Valid || claims.ObjectID != id || claims.Purpose != purpose || claims.Subject == "" || (purpose != MediaPurposeBrowser && purpose != MediaPurposeUpstream) || (purpose == MediaPurposeBrowser && claims.SessionHash == "") {
		return mediaAccessClaims{}, ErrMediaForbidden
	}
	validator := jwt.NewValidator(jwt.WithExpirationRequired(), jwt.WithIssuer(mediaTicketIssuer), jwt.WithIssuedAt(), jwt.WithTimeFunc(func() time.Time { return current }))
	if err := validator.Validate(&claims); err != nil {
		// Only an otherwise-valid, authenticated media ticket may report expiry.
		if errors.Is(err, jwt.ErrTokenExpired) && claims.Issuer == mediaTicketIssuer && (claims.NotBefore == nil || !current.Before(claims.NotBefore.Time)) && (claims.IssuedAt == nil || !current.Before(claims.IssuedAt.Time)) {
			return claims, ErrMediaTicketExpired
		}
		return mediaAccessClaims{}, ErrMediaForbidden
	}
	return claims, nil
}

// authorizedStorageObjectTicket is shared by original media and derived thumbnails.
// Callers must complete this boundary before reading any cached object bytes.
func authorizedStorageObjectTicket(ctx context.Context, id, purpose, ticket string, current time.Time) (model.StorageObject, mediaAccessClaims, error) {
	claims, ticketErr := parseMediaAccessTicket(ticket, id, purpose, current)
	if ticketErr != nil && !errors.Is(ticketErr, ErrMediaTicketExpired) {
		return model.StorageObject{}, mediaAccessClaims{}, ticketErr
	}
	if purpose == MediaPurposeBrowser {
		user, ok := UserFromContext(ctx)
		hash, _ := ctx.Value(mediaSessionContextKey{}).(string)
		if !ok || user.ID == "" {
			return model.StorageObject{}, mediaAccessClaims{}, ErrMediaAuthentication
		}
		if user.ID != claims.Subject || hash == "" || hash != claims.SessionHash {
			return model.StorageObject{}, mediaAccessClaims{}, ErrMediaForbidden
		}
	} else {
		ctx = WithUser(ctx, model.AuthUser{ID: claims.Subject})
	}
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		return model.StorageObject{}, mediaAccessClaims{}, err
	}
	if ticketErr != nil {
		return model.StorageObject{}, mediaAccessClaims{}, ticketErr
	}
	provider := serverStorageProvider()
	if object.ProviderID != provider.ID || object.Bucket != provider.Bucket || object.Direct {
		return model.StorageObject{}, mediaAccessClaims{}, ErrMediaForbidden
	}
	return object, claims, nil
}

// StorageObjectContentRedirect authorizes a ticket, then signs an internal transfer.
// It performs no file GET/HEAD and never opens a response body.
func StorageObjectContentRedirect(ctx context.Context, id, purpose, ticket, method string) (model.StorageObject, string, error) {
	current := time.Now()
	object, claims, err := authorizedStorageObjectTicket(ctx, id, purpose, ticket, current)
	if err != nil {
		return model.StorageObject{}, "", err
	}
	provider := serverStorageProvider()
	remaining := claims.ExpiresAt.Time.Sub(current)
	if remaining > 5*time.Minute {
		remaining = 5 * time.Minute
	}
	// S3 signs whole seconds; a still-valid sub-second ticket must not produce
	// an immediately invalid X-Amz-Expires=0 internal transfer.
	if remaining < time.Second {
		remaining = time.Second
	}
	signed, err := presignInternalS3Read(ctx, provider, object.ObjectKey, method, remaining)
	if err != nil {
		return model.StorageObject{}, "", err
	}
	redirect, err := internalStorageRedirect(signed)
	return object, redirect, err
}

type mediaPresignerIdentity struct{ endpoint, region, accessKey, secret string }

var mediaPresignerCache struct {
	sync.Mutex
	identity mediaPresignerIdentity
	client   *s3.PresignClient
}

func configuredMediaPresigner(provider model.StorageProvider) *s3.PresignClient {
	identity := mediaPresignerIdentity{provider.Endpoint, storageRegion(provider), provider.AccessKeyID, provider.SecretAccessKey}
	mediaPresignerCache.Lock()
	defer mediaPresignerCache.Unlock()
	if mediaPresignerCache.client == nil || mediaPresignerCache.identity != identity {
		client := s3.NewFromConfig(aws.Config{Region: identity.region, Credentials: credentials.NewStaticCredentialsProvider(identity.accessKey, identity.secret, "")}, func(options *s3.Options) {
			options.BaseEndpoint = aws.String(strings.TrimRight(identity.endpoint, "/"))
			options.UsePathStyle = true
		})
		mediaPresignerCache.client = s3.NewPresignClient(client)
		mediaPresignerCache.identity = identity
	}
	return mediaPresignerCache.client
}

func presignInternalS3Read(ctx context.Context, provider model.StorageProvider, key, method string, expires time.Duration) (string, error) {
	endpoint, err := url.Parse(provider.Endpoint)
	if err != nil || endpoint.Scheme != "http" || (endpoint.Host != "silo:9000" && endpoint.Host != "127.0.0.1:9000") || (endpoint.Path != "" && endpoint.Path != "/") || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || !provider.UsePathStyle || expires <= 0 {
		return "", errors.New("private media requires the configured internal Silo endpoint and path-style S3")
	}
	presigner := configuredMediaPresigner(provider)
	options := func(options *s3.PresignOptions) { options.Expires = expires }
	switch method {
	case http.MethodGet:
		result, err := presigner.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(provider.Bucket), Key: aws.String(key)}, options)
		if err != nil {
			return "", errors.New("signing private media GET failed")
		}
		return result.URL, nil
	case http.MethodHead:
		result, err := presigner.PresignHeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(provider.Bucket), Key: aws.String(key)}, options)
		if err != nil {
			return "", errors.New("signing private media HEAD failed")
		}
		return result.URL, nil
	default:
		return "", ErrMediaForbidden
	}
}

func internalStorageRedirect(signed string) (string, error) {
	value, err := url.Parse(signed)
	if err != nil || value.Scheme != "http" || (value.Host != "silo:9000" && value.Host != "127.0.0.1:9000") || value.User != nil || value.RawQuery == "" || value.Fragment != "" {
		return "", ErrMediaForbidden
	}
	// Nginx decodes the internal URI once before its regex location captures it.
	// Escape percent signs again so the capture retains the S3 canonical path.
	return "/_protected_storage/" + value.Host + (&url.URL{Path: value.EscapedPath()}).EscapedPath() + "?" + value.RawQuery, nil
}

func ResolveUpstreamMediaURL(ctx context.Context, value string) (string, error) {
	id, own, err := storageMediaObjectID(value)
	if err != nil {
		return "", err
	}
	if !own {
		return value, nil
	}
	access, err := IssueStorageObjectAccess(ctx, id, MediaPurposeUpstream)
	return access.URL, err
}

func NormalizeStorageMediaURL(ctx context.Context, value string) (string, error) {
	id, own, err := storageMediaObjectID(value)
	if err != nil {
		return "", err
	}
	if !own {
		return value, nil
	}
	object, err := ReadableStorageObject(ctx, id)
	if err != nil {
		return "", err
	}
	return publicStorageObjectURL(object), nil
}

func storageMediaObjectID(value string) (string, bool, error) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return "", false, nil
	}
	if parsed.User != nil {
		return "", false, nil
	}
	logicalPath := ""
	if parsed.Scheme == "" && parsed.Host == "" && strings.HasPrefix(parsed.Path, "/") {
		logicalPath = parsed.Path
	} else if base, err := url.Parse(strings.TrimRight(config.Cfg.PublicBaseURL, "/")); err == nil && base.Host != "" && parsed.Scheme == base.Scheme && strings.EqualFold(parsed.Host, base.Host) {
		prefix := strings.TrimRight(base.Path, "/")
		if strings.HasPrefix(parsed.Path, prefix+"/") {
			logicalPath = strings.TrimPrefix(parsed.Path, prefix)
		}
	}
	for _, prefix := range []string{"/api/files/", "/media/files/"} {
		if strings.HasPrefix(logicalPath, prefix) {
			rest := strings.TrimPrefix(logicalPath, prefix)
			id, suffix, ok := strings.Cut(rest, "/")
			if !ok || id == "" || suffix != "content" {
				return "", true, ErrMediaForbidden
			}
			return id, true, nil
		}
	}
	provider := serverStorageProvider()
	bases := []string{config.Cfg.StoragePublicURL}
	for _, endpoint := range []string{provider.Endpoint, config.Cfg.StoragePresignEndpoint} {
		provider.Endpoint = endpoint
		if endpoint != "" {
			if base, err := s3ObjectURL(provider, ""); err == nil {
				bases = append(bases, strings.TrimRight(base.String(), "/"))
			}
		}
	}
	for _, rawBase := range bases {
		base, err := url.Parse(strings.TrimRight(rawBase, "/"))
		if err != nil || base.Host == "" || parsed.Scheme != base.Scheme || !strings.EqualFold(parsed.Host, base.Host) {
			continue
		}
		prefix := strings.TrimRight(base.Path, "/") + "/"
		if !strings.HasPrefix(parsed.Path, prefix) {
			continue
		}
		object, err := repository.GetStorageObjectByKey(strings.TrimPrefix(parsed.Path, prefix))
		if err != nil {
			return "", true, ErrMediaForbidden
		}
		return object.ID, true, nil
	}
	return "", false, nil
}

func uploadedStorageObject(ctx context.Context, object model.StorageObject) (UploadedStorageObject, error) {
	result := UploadedStorageObject{ID: object.ID, URL: publicStorageObjectURL(object), StorageKey: "server:" + object.ID, Bytes: object.Bytes, MimeType: object.MimeType, DurationMs: object.DurationMs}
	// Background jobs have an actor but no browser login session. Their result
	// remains stable; the browser resolves storageKey when displaying the result.
	if hash, _ := ctx.Value(mediaSessionContextKey{}).(string); hash == "" {
		return result, nil
	}
	access, err := IssueStorageObjectAccess(ctx, object.ID, MediaPurposeBrowser)
	if err != nil {
		return UploadedStorageObject{}, err
	}
	result.URL, result.ExpiresAt = access.URL, access.ExpiresAt
	return result, nil
}
