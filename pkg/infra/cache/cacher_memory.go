// Copyright 2025 sigma
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/samber/hot"
	"golang.org/x/sync/singleflight"

	"github.com/go-sigma/sigma/pkg/config"
)

type memoryCacher[T any] struct {
	config  *config.Configuration
	cache   *hot.HotCache[string, T]
	prefix  string
	fetcher Fetcher[T]
	options Options
	group   singleflight.Group
}

// newMemory returns a new Cacher.
func newMemory[T any](config *config.Configuration, prefix string, fetcher Fetcher[T], options Options) (Cacher[T], error) {
	size := config.Cache.Inmemory.Size
	if size <= 0 {
		return nil, fmt.Errorf("inmemory cache size must be greater than zero")
	}
	return &memoryCacher[T]{
		config:  config,
		cache:   hot.NewHotCache[string, T](hot.TwoQueue, size).Build(),
		prefix:  prefix,
		fetcher: fetcher,
		options: options,
	}, nil
}

// Set sets the value of given key if it is new to the cache.
// Param val should not be nil.
func (c *memoryCacher[T]) Set(_ context.Context, key string, val T, ttls ...time.Duration) error {
	c.set(genKey(c.config, c.prefix, key), val, c.ttl(ttls...))
	c.cache.Delete(genNegativeKey(c.config, c.prefix, key))
	return nil
}

// Get tries to fetch a value corresponding to the given key from the cache.
// If error occurs during the first time fetching, it will be cached until the
// sequential fetching triggered by the refresh goroutine succeed.
func (c *memoryCacher[T]) Get(ctx context.Context, key string) (T, error) {
	if result, ok, err := c.getCached(key); ok || err != nil {
		return result, err
	}

	recordCacheRequest(backendMemory, c.prefix, resultMiss)
	var zero T
	if c.fetcher == nil {
		return zero, ErrNotFound
	}

	value, err, _ := c.group.Do(genKey(c.config, c.prefix, key), func() (any, error) {
		if result, ok, err := c.getCached(key); ok || err != nil {
			return result, err
		}

		startedAt := time.Now()
		result, err := c.fetcher(ctx, key)
		if err != nil {
			observeCacheFetch(backendMemory, c.prefix, resultFetchError, startedAt)
			if c.options.IsNotFound(err) {
				c.setNegative(key)
				return result, ErrNotFound
			}
			return result, err
		}
		observeCacheFetch(backendMemory, c.prefix, resultMiss, startedAt)
		err = c.Set(ctx, key, result)
		if err != nil {
			recordCacheRequest(backendMemory, c.prefix, resultSetError)
			return result, fmt.Errorf("set value failed: %w", err)
		}
		return result, nil
	})
	if err != nil {
		return zero, err
	}
	result, ok := value.(T)
	if !ok {
		return zero, fmt.Errorf("cache value type mismatch")
	}
	return result, nil
}

// Del deletes the value corresponding to the given key from the cache.
func (c *memoryCacher[T]) Del(_ context.Context, key string) error {
	c.cache.Delete(genKey(c.config, c.prefix, key))
	c.cache.Delete(genNegativeKey(c.config, c.prefix, key))
	return nil
}

func (c *memoryCacher[T]) getCached(key string) (T, bool, error) {
	result, ok, err := c.cache.Get(genKey(c.config, c.prefix, key))
	if err != nil {
		var zero T
		return zero, false, fmt.Errorf("get value failed: %w", err)
	}
	if ok {
		recordCacheRequest(backendMemory, c.prefix, resultHit)
		return result, true, nil
	}

	_, ok, err = c.cache.Get(genNegativeKey(c.config, c.prefix, key))
	if err != nil {
		var zero T
		return zero, false, fmt.Errorf("get negative value failed: %w", err)
	}
	if ok {
		var zero T
		recordCacheRequest(backendMemory, c.prefix, resultNegativeHit)
		return zero, false, ErrNotFound
	}

	var zero T
	return zero, false, nil
}

func (c *memoryCacher[T]) setNegative(key string) {
	var zero T
	c.set(genNegativeKey(c.config, c.prefix, key), zero, c.options.NegativeTTL)
}

func (c *memoryCacher[T]) set(key string, val T, ttl time.Duration) {
	if ttl > 0 {
		c.cache.SetWithTTL(key, val, ttl)
		return
	}
	c.cache.Set(key, val)
}

func (c *memoryCacher[T]) ttl(ttls ...time.Duration) time.Duration {
	ttl := c.options.TTL
	if len(ttls) > 0 {
		ttl = ttls[0]
	}
	return ttl
}
