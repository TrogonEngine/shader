package codegen

import (
	"sync"

	"github.com/trogonengine/shader/ir"
)

// maxPooledArenaWords is the largest word arena (1 MiB) a Backend may hold
// to go back into backendPool, so that one very large module does not keep
// its memory alive for every later compile.
const maxPooledArenaWords = 1 << 18

// backendPool holds Backends between Compile calls: a new Backend makes
// some 35 maps and a 2048-word arena, which cost more than writing a small
// module.
var backendPool = sync.Pool{
	New: func() any { return NewBackend(Options{}) },
}

// Compile translates module to SPIR-V with options, using a Backend from a
// pool. The binary returned is a new slice (ModuleBuilder.Build), so it
// shares no memory with the Backend, which goes back to the pool.
func Compile(module *ir.Module, options Options) ([]byte, error) {
	b := backendPool.Get().(*Backend)
	b.setOptions(options)
	binary, err := b.Compile(module)
	b.release()
	if b.builder == nil || len(b.builder.arena.buf) <= maxPooledArenaWords {
		backendPool.Put(b)
	}
	return binary, err
}

// release drops what the Backend holds of the last Compile, its module and
// options among it, so that a pooled Backend keeps no caller's data alive.
func (b *Backend) release() {
	b.Reset()
	b.options = Options{}
	if b.builder != nil {
		b.builder.Reset(Version1_0)
	}
}
