package scripts

import (
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// removed are the globals of gopher-lua's base library a script does not
// get: file and module loading (dofile, loadfile, require, module), function
// environments, the collector, and gopher-lua's debugging helpers. load and
// loadstring are replaced by versions with a size limit, print by one that
// collects the output.
var removed = []string{
	"dofile", "loadfile", "require", "module", "getfenv", "setfenv",
	"newproxy", "collectgarbage", "_printregs", "_GOPHER_LUA_VERSION",
}

// newState makes a Lua state with only the sandbox's libraries.
func newState() *lua.LState {
	L := lua.NewState(lua.Options{
		SkipOpenLibs:        true,
		CallStackSize:       callStack,
		RegistrySize:        registrySize,
		RegistryMaxSize:     registryMaxSize,
		RegistryGrowStep:    registrySize,
		MinimizeStackMemory: true,
	})
	for _, lib := range []struct {
		name string
		open lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		L.Push(L.NewFunction(lib.open))
		L.Push(lua.LString(lib.name))
		L.Call(1, 0)
	}
	g := L.G.Global
	for _, n := range removed {
		g.RawSetString(n, lua.LNil)
	}
	g.RawSetString("load", L.NewFunction(baseLoad))
	g.RawSetString("loadstring", L.NewFunction(baseLoadString))
	if s, ok := g.RawGetString("string").(*lua.LTable); ok {
		s.RawSetString("dump", lua.LNil)
		s.RawSetString("find", L.NewFunction(strFind))
		s.RawSetString("match", L.NewFunction(strMatch))
		gm := L.NewFunction(strGmatch)
		s.RawSetString("gmatch", gm)
		s.RawSetString("gfind", gm)
		s.RawSetString("gsub", L.NewFunction(strGsub))
		s.RawSetString("rep", L.NewFunction(strRep))
		s.RawSetString("format", L.NewFunction(strFormat))
	}
	if t, ok := g.RawGetString("table").(*lua.LTable); ok {
		t.RawSetString("concat", L.NewFunction(tableConcat))
	}
	// The registry's table of loaded modules is not reachable from a script
	// (there is no debug.getregistry), but it should not keep anything.
	return L
}

// loadChunk compiles a chunk for load and loadstring: nil and a message on
// failure, as in Lua.
func loadChunk(L *lua.LState, src, name string) int {
	p, err := compile(src, name)
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(L.NewFunctionFromProto(p))
	return 1
}

// baseLoadString is loadstring(s [, name]).
func baseLoadString(L *lua.LState) int {
	s := L.CheckString(1)
	name := L.OptString(2, "=(load)")
	if len(s) > MaxSource {
		L.Push(lua.LNil)
		L.Push(lua.LString("chunk is too large"))
		return 2
	}
	return loadChunk(L, s, chunkName(name))
}

// baseLoad is load(f [, name]) of Lua 5.1, which reads the chunk from a
// function; a string is accepted too, as in later versions.
func baseLoad(L *lua.LState) int {
	name := chunkName(L.OptString(2, "=(load)"))
	if s, ok := L.Get(1).(lua.LString); ok {
		if len(s) > MaxSource {
			L.Push(lua.LNil)
			L.Push(lua.LString("chunk is too large"))
			return 2
		}
		return loadChunk(L, string(s), name)
	}
	fn := L.CheckFunction(1)
	var b strings.Builder
	for {
		L.Push(fn)
		L.Call(0, 1)
		v := L.Get(-1)
		L.Pop(1)
		if v == lua.LNil {
			break
		}
		s, ok := v.(lua.LString)
		if !ok {
			L.Push(lua.LNil)
			L.Push(lua.LString("reader function must return a string"))
			return 2
		}
		if s == "" {
			break
		}
		if b.Len()+len(s) > MaxSource {
			L.Push(lua.LNil)
			L.Push(lua.LString("chunk is too large"))
			return 2
		}
		b.WriteString(string(s))
	}
	return loadChunk(L, b.String(), name)
}

// chunkName strips Lua's "=" and "@" markers and bounds the name.
func chunkName(n string) string {
	n = strings.TrimLeft(n, "=@")
	return clip(n, 60)
}
