// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package cache

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/authelia/authelia/v4/internal/configuration/schema"
	"github.com/authelia/authelia/v4/internal/session"
	"github.com/authelia/authelia/v4/internal/utils"
)

// The NewRedisStandalone creates a Redis Provider that uses a standalone redis or redis compliant server.
func NewRedisStandalone(config *schema.RedisCache, rootCAs *x509.CertPool) *Redis {
	options := &redis.Options{
		Network:               config.Address.Network(),
		Addr:                  config.Address.NetworkAddress(),
		ClientName:            getClientName(),
		Protocol:              3,
		Username:              config.Username,
		Password:              config.Password,
		DB:                    config.Database,
		MaxRetries:            config.MaximumRetries,
		MinRetryBackoff:       config.MinimumRetryBackoff,
		MaxRetryBackoff:       config.MaximumRetryBackoff,
		DialTimeout:           config.DialTimeout,
		DialerRetries:         config.DialerRetries,
		DialerRetryTimeout:    config.DialerRetryTimeout,
		ReadTimeout:           config.ReadTimeout,
		WriteTimeout:          config.WriteTimeout,
		ContextTimeoutEnabled: config.ContextTimeoutEnabled,
		ReadBufferSize:        config.ReadBufferSize,
		WriteBufferSize:       config.WriteBufferSize,
		PoolFIFO:              config.PoolFIFO,
		PoolSize:              config.PoolSize,
		MaxConcurrentDials:    config.MaximumConcurrentDials,
		PoolTimeout:           config.PoolTimeout,
		MinIdleConns:          config.PoolMinimumIdleConnections,
		MaxIdleConns:          config.PoolMaximumIdleConnections,
		MaxActiveConns:        config.PoolMaximumConnections,
		ConnMaxIdleTime:       config.IdleTimeout,
		ConnMaxLifetime:       config.ConnectionLifetime,
		ConnMaxLifetimeJitter: config.ConnectionLifetimeJitter,
		TLSConfig:             utils.NewTLSConfig(config.TLS, rootCAs),
		FailingTimeoutSeconds: getFailingTimeoutSeconds(config.FailingTimeout),
	}

	return NewRedis(redis.NewClient(options), redisVariantStandalone)
}

// The NewRedisSentinel creates a Redis Provider that uses a redis or redis compliant server which supports sentinel.
func NewRedisSentinel(config *schema.RedisSentinelCache, rootCAs *x509.CertPool) *Redis {
	addresses := make([]string, len(config.Addresses))

	for i, address := range config.Addresses {
		addresses[i] = address.NetworkAddress()
	}

	options := &redis.FailoverOptions{
		MasterName:              config.MasterName,
		SentinelAddrs:           addresses,
		ClientName:              getClientName(),
		SentinelUsername:        config.SentinelUsername,
		SentinelPassword:        config.SentinelPassword,
		RouteByLatency:          config.RouteByLatency,
		RouteRandomly:           config.RouteRandomly,
		ReplicaOnly:             config.ReplicaOnly,
		UseDisconnectedReplicas: config.UseDisconnectedReplicas,
		Protocol:                3,
		Username:                config.Username,
		Password:                config.Password,
		DB:                      config.Database,
		MaxRetries:              config.MaximumRetries,
		MinRetryBackoff:         config.MinimumRetryBackoff,
		MaxRetryBackoff:         config.MaximumRetryBackoff,
		DialTimeout:             config.DialTimeout,
		DialerRetries:           config.DialerRetries,
		DialerRetryTimeout:      config.DialerRetryTimeout,
		ReadTimeout:             config.ReadTimeout,
		WriteTimeout:            config.WriteTimeout,
		ContextTimeoutEnabled:   config.ContextTimeoutEnabled,
		ReadBufferSize:          config.ReadBufferSize,
		WriteBufferSize:         config.WriteBufferSize,
		PoolFIFO:                config.PoolFIFO,
		PoolSize:                config.PoolSize,
		MaxConcurrentDials:      config.MaximumConcurrentDials,
		PoolTimeout:             config.PoolTimeout,
		MinIdleConns:            config.PoolMinimumIdleConnections,
		MaxIdleConns:            config.PoolMaximumIdleConnections,
		MaxActiveConns:          config.PoolMaximumConnections,
		ConnMaxIdleTime:         config.IdleTimeout,
		ConnMaxLifetime:         config.ConnectionLifetime,
		ConnMaxLifetimeJitter:   config.ConnectionLifetimeJitter,
		TLSConfig:               utils.NewTLSConfig(config.TLS, rootCAs),
		FailingTimeoutSeconds:   getFailingTimeoutSeconds(config.FailingTimeout),
	}

	var client redis.Cmdable

	switch config.SentinelMode {
	case schema.RedisSentinelModeCluster:
		client = redis.NewFailoverClusterClient(options)
	default:
		client = redis.NewFailoverClient(options)
	}

	return NewRedis(client, redisVariantSentinel)
}

// The NewRedisCluster creates a Redis Provider that uses a redis or redis compliant server which supports clustering.
func NewRedisCluster(config *schema.RedisClusterCache, rootCAs *x509.CertPool) (r *Redis) {
	addresses := make([]string, len(config.Addresses))

	for i, address := range config.Addresses {
		addresses[i] = address.NetworkAddress()
	}

	options := &redis.ClusterOptions{
		Addrs:                      addresses,
		ClientName:                 getClientName(),
		MaxRedirects:               config.MaximumRedirects,
		ReadOnly:                   config.RouteByReplica,
		RouteByLatency:             config.RouteByLatency,
		RouteRandomly:              config.RouteRandomly,
		Protocol:                   3,
		Username:                   config.Username,
		Password:                   config.Password,
		MaxRetries:                 config.MaximumRetries,
		MinRetryBackoff:            config.MinimumRetryBackoff,
		MaxRetryBackoff:            config.MaximumRetryBackoff,
		DialTimeout:                config.DialTimeout,
		DialerRetries:              config.DialerRetries,
		DialerRetryTimeout:         config.DialerRetryTimeout,
		ReadTimeout:                config.ReadTimeout,
		WriteTimeout:               config.WriteTimeout,
		ContextTimeoutEnabled:      config.ContextTimeoutEnabled,
		MaxConcurrentDials:         config.MaximumConcurrentDials,
		PoolFIFO:                   config.PoolFIFO,
		PoolSize:                   config.PoolSize,
		PoolTimeout:                config.PoolTimeout,
		MinIdleConns:               config.PoolMinimumIdleConnections,
		MaxIdleConns:               config.PoolMaximumIdleConnections,
		MaxActiveConns:             config.PoolMaximumConnections,
		ConnMaxIdleTime:            config.IdleTimeout,
		ConnMaxLifetime:            config.ConnectionLifetime,
		ConnMaxLifetimeJitter:      config.ConnectionLifetimeJitter,
		ReadBufferSize:             config.ReadBufferSize,
		WriteBufferSize:            config.WriteBufferSize,
		TLSConfig:                  utils.NewTLSConfig(config.TLS, rootCAs),
		DisableRoutingPolicies:     false,
		FailingTimeoutSeconds:      getFailingTimeoutSeconds(config.FailingTimeout),
		ClusterStateReloadInterval: config.ClusterStateReloadInterval,
	}

	return NewRedis(redis.NewClusterClient(options), redisVariantCluster)
}

// NewRedis returns a new Redis Provider for the given client, where the variant records which of the standalone,
// sentinel, or cluster deployments it was built for.
func NewRedis(client redis.Cmdable, variant string) *Redis {
	return &Redis{
		client:  client,
		variant: variant,
	}
}

// Redis is a Provider which stores sessions in Redis.
type Redis struct {
	client  redis.Cmdable
	variant string
}

// Variant returns which of the standalone, sentinel, or cluster deployments the Redis Provider was built for.
func (r *Redis) Variant() string {
	return r.variant
}

// StartupCheck implements the Provider interface, pinging the server to confirm it is reachable.
func (r *Redis) StartupCheck() (err error) {
	return r.client.Ping(context.Background()).Err()
}

// SessionGet implements the Provider interface. The data and remaining TTL are read by a script so they describe the
// same instant. The script is deliberately run with EVALSHA rather than EVALSHA_RO so it's always sent to the master even
// when read-only commands are routed to replicas, as a replica which lags behind could report a session which was just
// saved as missing or out of date, and the superseded save detection relies on reading the latest data.
func (r *Redis) SessionGet(ctx context.Context, issuer, id string) (record session.Record, err error) {
	var result []any

	if result, err = redisSessionGet.Run(ctx, r.client, []string{getSessionKey(issuer, id)}).Slice(); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}

	data := getRedisValue[string](result, 0)

	if len(data) == 0 {
		return nil, nil
	}

	var ttl time.Duration

	if milliseconds := getRedisValue[int64](result, 1); milliseconds > 0 {
		ttl = time.Duration(milliseconds) * time.Millisecond
	}

	return session.NewRecordWithTTL(id, []byte(data), ttl), nil
}

// SessionGetByPublicID implements the Provider interface. The public id index is maintained separately from the session
// it refers to, so it's only trusted when that session still records the public id. As the index is only updated once a
// session which moved to a new id has been saved under it, a session which was moved is looked up at the id it moved
// to. A session whose move is still in progress, as it's not yet saved under that id, is returned without any data, as
// it may not be treated as absent. Every read is performed by a script for the same reason as SessionGet, as a session
// which is missing from a replica which lags behind may not be treated as absent either.
func (r *Redis) SessionGetByPublicID(ctx context.Context, issuer, pid string) (record session.Record, err error) {
	var id string

	if id, err = redisSessionGetPublicID.Run(ctx, r.client, []string{getSessionPublicKey(issuer, pid)}).Text(); err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}

		return nil, err
	}

	var values []any

	if values, err = r.sessionGetPublicIDFields(ctx, issuer, id); err != nil {
		return nil, err
	}

	data, recorded, moved := getRedisValue[string](values, 0), getRedisValue[string](values, 1), getRedisValue[string](values, 2)

	if len(data) == 0 && len(moved) != 0 {
		if values, err = r.sessionGetPublicIDFields(ctx, issuer, moved); err != nil {
			return nil, err
		}

		id, data, recorded = moved, getRedisValue[string](values, 0), getRedisValue[string](values, 1)

		if len(data) == 0 && len(getRedisValue[string](values, 3)) == 0 {
			return session.NewRecord(id, nil), nil
		}
	}

	if len(data) == 0 || recorded != pid {
		return nil, nil
	}

	return session.NewRecord(id, []byte(data)), nil
}

func (r *Redis) sessionGetPublicIDFields(ctx context.Context, issuer, id string) (values []any, err error) {
	return redisSessionGetPublicIDFields.Run(ctx, r.client, []string{getSessionKey(issuer, id)}).Slice()
}

// SessionGetIDsByUsername returns the signatures of every unexpired session belonging to the given username and issuer.
// Expired members are dropped from the index before it is read, as a sorted set has no per member expiry of its own.
func (r *Redis) SessionGetIDsByUsername(ctx context.Context, issuer, username string) (ids []string, err error) {
	if username == "" {
		return nil, nil
	}

	key := getSessionUserKey(issuer, username)

	pipe := r.client.TxPipeline()

	pipe.ZRemRangeByScore(ctx, key, redisScoreMinimum, getSessionScoreNow())

	zrange := pipe.ZRange(ctx, key, 0, -1)

	if _, err = pipe.Exec(ctx); err != nil {
		return nil, err
	}

	return zrange.Result()
}

// SessionSave implements the Provider interface. The session is saved by a script so that the save is discarded
// atomically when the session was moved to a new id after the caller retrieved it, as saving it would restore the
// session under the id it was moved from. The indexes which refer to the session are updated once it's saved, which is
// a separate step the session may be moved between. The public id index is therefore only written when it's missing or
// already refers to this id, so a save which completes after the session was moved doesn't point the index back at
// the id it was moved from, and neither index is ever shortened, so saves which complete out of order leave both at the
// later expiration.
func (r *Redis) SessionSave(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	return r.sessionSaveAndIndex(ctx, issuer, id, pid, username, expiration, false, nil, data)
}

// SessionSaveData updates the session data. Every key which refers to the session has its expiry refreshed alongside it,
// as each is a distinct key with an independent TTL which would otherwise lapse while the session is still alive. When
// previous isn't nil the session is only updated if its data is still exactly previous. A session which no longer exists
// is never written and session.ErrSessionSuperseded is returned instead.
func (r *Redis) SessionSaveData(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, previous, data []byte) (err error) {
	return r.sessionSaveAndIndex(ctx, issuer, id, pid, username, expiration, true, previous, data)
}

func (r *Redis) sessionSaveAndIndex(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, update bool, previous, data []byte) (err error) {
	var previousPID, previousUsername string

	if previousPID, previousUsername, err = r.sessionSave(ctx, issuer, id, pid, username, expiration, update, previous, data); err != nil {
		return err
	}

	if err = r.sessionIndexSaved(ctx, issuer, id, pid, username, expiration); err != nil {
		return err
	}

	if previousPID != "" && previousPID != pid {
		if err = r.sessionRetirePublicID(ctx, issuer, id, previousPID); err != nil {
			return err
		}
	}

	if previousUsername != "" && previousUsername != username {
		if err = r.sessionRetireUsername(ctx, issuer, id, previousUsername); err != nil {
			return err
		}
	}

	return nil
}

// SessionTouch implements the Provider interface. The session is extended by a script so that a session which was
// destroyed or moved isn't extended, and the indexes which refer to it are only extended once it has been. The indexes
// are only ever extended, so concurrent touches which complete out of order leave them at the later expiration, and an
// index entry is never recreated, so a session destroyed or moved between extending it and its indexes doesn't leave
// an index entry which refers to it behind.
func (r *Redis) SessionTouch(ctx context.Context, issuer, id, pid, username string, expiration time.Duration) (err error) {
	milliseconds := getSessionExpirationMilliseconds(expiration)

	if milliseconds == 0 {
		return nil
	}

	var touched int64

	if touched, err = redisSessionTouch.Run(ctx, r.client, []string{getSessionKey(issuer, id)}, milliseconds).Int64(); err != nil {
		return err
	}

	if touched == 0 {
		return nil
	}

	return r.sessionTouchIndex(ctx, issuer, id, pid, username, expiration)
}

// SessionDelete implements the Provider interface. The indexes named by the caller are retired, falling back to those the
// session recorded when the caller doesn't name them.
func (r *Redis) SessionDelete(ctx context.Context, issuer, id, pid, username string) (err error) {
	var (
		result                        []any
		previousPID, previousUsername string
	)

	if result, err = redisSessionDelete.Run(ctx, r.client, []string{getSessionKey(issuer, id)}).Slice(); err != nil {
		return err
	}

	previousPID, previousUsername = getRedisValue[string](result, 0), getRedisValue[string](result, 1)

	if pid == "" {
		pid = previousPID
	}

	if username == "" {
		username = previousUsername
	}

	if pid != "" {
		if err = r.sessionRetirePublicID(ctx, issuer, id, pid); err != nil {
			return err
		}
	}

	if username != "" {
		if err = r.sessionRetireUsername(ctx, issuer, id, username); err != nil {
			return err
		}
	}

	return nil
}

// SessionChangeID moves a session to a new id. The session at the old id is atomically replaced with a marker recording
// the new id, which discards any later save of the old id, before the session is written to the new id. The data is
// written rather than the old key being renamed, as the caller reseals the session against the id it is stored under,
// and the old and new keys are in different slots of a cluster. The public id index is overwritten unconditionally, as
// only the move knows the id the session is now stored under. A session which no longer exists is not recreated, and
// session.ErrSessionSuperseded is returned instead.
func (r *Redis) SessionChangeID(ctx context.Context, issuer, oldID, id, pid, username string, expiration time.Duration, data []byte) (err error) {
	var (
		result                        []any
		previousPID, previousUsername string
	)

	if result, err = redisSessionMove.Run(ctx, r.client, []string{getSessionKey(issuer, oldID)}, id, getSessionExpirationMilliseconds(expiration)).Slice(); err != nil {
		return err
	}

	if getRedisValue[int64](result, 0) == 0 {
		return session.ErrSessionSuperseded
	}

	previousPID, previousUsername = getRedisValue[string](result, 1), getRedisValue[string](result, 2)

	if _, _, err = r.sessionSave(ctx, issuer, id, pid, username, expiration, false, nil, data); err != nil {
		return err
	}

	if err = r.sessionIndex(ctx, issuer, id, pid, username, expiration); err != nil {
		return err
	}

	if previousPID != "" && previousPID != pid {
		if err = r.sessionRetirePublicID(ctx, issuer, oldID, previousPID); err != nil {
			return err
		}
	}

	if previousUsername != "" {
		if err = r.sessionRetireUsername(ctx, issuer, oldID, previousUsername); err != nil {
			return err
		}
	}

	return nil
}

func (r *Redis) sessionSave(ctx context.Context, issuer, id, pid, username string, expiration time.Duration, update bool, previous, data []byte) (previousPID, previousUsername string, err error) {
	var (
		result  []any
		compare = "0"
		exists  = "0"
	)

	if previous != nil {
		compare = "1"
	}

	if update {
		exists = "1"
	}

	if result, err = redisSessionSave.Run(ctx, r.client, []string{getSessionKey(issuer, id)}, data, getSessionExpirationMilliseconds(expiration), pid, username, compare, previous, exists).Slice(); err != nil {
		return "", "", err
	}

	if getRedisValue[int64](result, 0) == 0 {
		return "", "", session.ErrSessionSuperseded
	}

	return getRedisValue[string](result, 1), getRedisValue[string](result, 2), nil
}

func (r *Redis) sessionIndex(ctx context.Context, issuer, id, pid, username string, expiration time.Duration) (err error) {
	if pid == "" && username == "" {
		return nil
	}

	if _, err = r.client.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		if pid != "" {
			pipe.Set(ctx, getSessionPublicKey(issuer, pid), id, getSessionIndexExpiration(expiration))
		}

		if username != "" {
			pipe.ZAdd(ctx, getSessionUserKey(issuer, username), redis.Z{Score: getSessionScore(expiration), Member: id})
		}

		return nil
	}); err != nil {
		return fmt.Errorf("error updating the session indexes: %w", err)
	}

	return nil
}

func (r *Redis) sessionIndexSaved(ctx context.Context, issuer, id, pid, username string, expiration time.Duration) (err error) {
	if pid != "" {
		if err = redisSessionIndexPublicID.Run(ctx, r.client, []string{getSessionPublicKey(issuer, pid)}, id, getSessionIndexExpiration(expiration).Milliseconds()).Err(); err != nil {
			return fmt.Errorf("error updating the session public id index: %w", err)
		}
	}

	if username != "" {
		if err = redisSessionIndexUsername.Run(ctx, r.client, []string{getSessionUserKey(issuer, username)}, id, getSessionScoreArgument(expiration)).Err(); err != nil {
			return fmt.Errorf("error updating the session username index: %w", err)
		}
	}

	return nil
}

func (r *Redis) sessionTouchIndex(ctx context.Context, issuer, id, pid, username string, expiration time.Duration) (err error) {
	if pid != "" {
		if err = redisSessionTouchPublicID.Run(ctx, r.client, []string{getSessionPublicKey(issuer, pid)}, id, getSessionIndexExpiration(expiration).Milliseconds()).Err(); err != nil {
			return fmt.Errorf("error extending the session public id index: %w", err)
		}
	}

	if username != "" {
		if err = redisSessionTouchUsername.Run(ctx, r.client, []string{getSessionUserKey(issuer, username)}, id, strconv.FormatFloat(getSessionScore(expiration), 'f', -1, 64)).Err(); err != nil {
			return fmt.Errorf("error extending the session username index: %w", err)
		}
	}

	return nil
}

func (r *Redis) sessionRetirePublicID(ctx context.Context, issuer, id, pid string) (err error) {
	if err = redisDeleteIfEqual.Run(ctx, r.client, []string{getSessionPublicKey(issuer, pid)}, id).Err(); err != nil {
		return fmt.Errorf("error removing the session public id index: %w", err)
	}

	return nil
}

func (r *Redis) sessionRetireUsername(ctx context.Context, issuer, id, username string) (err error) {
	if err = r.client.ZRem(ctx, getSessionUserKey(issuer, username), id).Err(); err != nil {
		return fmt.Errorf("error removing the session from the username index: %w", err)
	}

	return nil
}

// SessionGarbageCollectionFrequency returns the frequency the username indexes are pruned at. The session and public id
// keys expire themselves, but a sorted set has no per member expiry so its expired members are only removed when the
// index is read or collected.
func (r *Redis) SessionGarbageCollectionFrequency(ctx context.Context) (frequency time.Duration) {
	return sessionGarbageCollectionFrequency
}

// SessionGarbageCollection removes expired members from every username index.
func (r *Redis) SessionGarbageCollection(ctx context.Context) (err error) {
	score := getSessionScoreNow()

	if cluster, ok := r.client.(*redis.ClusterClient); ok {
		return cluster.ForEachMaster(ctx, func(ctx context.Context, client *redis.Client) error {
			return r.sessionGarbageCollection(ctx, client, score)
		})
	}

	return r.sessionGarbageCollection(ctx, r.client, score)
}

func (r *Redis) sessionGarbageCollection(ctx context.Context, client redis.Cmdable, score string) (err error) {
	iter := client.Scan(ctx, 0, redisPrefixSessionUser+"*", redisScanCount).Iterator()

	for key := range iter.Vals(ctx) {
		if err = client.ZRemRangeByScore(ctx, key, redisScoreMinimum, score).Err(); err != nil {
			return fmt.Errorf("error removing expired sessions from the user index '%s': %w", key, err)
		}
	}

	return iter.Err()
}

func getSessionExpirationMilliseconds(expiration time.Duration) (milliseconds int64) {
	if expiration <= 0 {
		return 0
	}

	return max(expiration.Milliseconds(), 1)
}

func getSessionScore(expiration time.Duration) (score float64) {
	if expiration <= 0 {
		return math.Inf(1)
	}

	return float64(time.Now().Add(expiration).Unix())
}

func getSessionScoreArgument(expiration time.Duration) (score string) {
	if expiration <= 0 {
		return redisScoreMaximum
	}

	return strconv.FormatFloat(getSessionScore(expiration), 'f', -1, 64)
}

func getSessionScoreNow() (score string) {
	return strconv.FormatInt(time.Now().Unix(), 10)
}

func getSessionIndexExpiration(expiration time.Duration) time.Duration {
	if expiration <= 0 {
		return 0
	}

	return max(expiration.Truncate(time.Millisecond), time.Millisecond)
}

func getSessionUserKey(issuer, username string) (key string) {
	return getSessionSlotKey(redisPrefixSessionUser, issuer, username)
}

func getSessionPublicKey(issuer, pid string) (key string) {
	return getSessionSlotKey(redisPrefixSessionPublic, issuer, pid)
}

func getSessionKey(issuer, id string) (key string) {
	return getSessionSlotKey(redisPrefixSession, issuer, id)
}

func getSessionSlotKey(prefix, issuer, value string) (key string) {
	return prefix + issuer + redisKeySeparator + value + redisKeySeparatorSlot
}

func getRedisValue[T any](values []any, i int) (value T) {
	if i < len(values) {
		value, _ = values[i].(T)
	}

	return value
}

func getClientName() (name string) {
	version, _, _ := strings.Cut(utils.Version(), " ")

	return fmt.Sprintf(driverParameterFmtAppName, version)
}

func getFailingTimeoutSeconds(timeout time.Duration) (seconds int) {
	if timeout <= 0 {
		return 0
	}

	return max(int(timeout.Seconds()), 1)
}
