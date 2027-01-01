//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"syscall/js"
	"time"

	"github.com/yh2237/UtauTTS/internal/native"
)

var (
	engineOnce sync.Once
	engine     *native.Engine
	engineErr  error
)

func sharedEngine() (*native.Engine, error) {
	engineOnce.Do(func() {
		engine, engineErr = native.New(native.Config{
			VoiceDir:         "/voice",
			ModelDirectories: []string{"/models"},
			Yield:            yieldToHost,
		})
	})
	return engine, engineErr
}

const yieldInterval = 50 * time.Millisecond

var (
	asyncCalls int
	lastYield  time.Time
)

func yieldToHost() {
	if asyncCalls > 0 && time.Since(lastYield) >= yieldInterval {
		time.Sleep(time.Millisecond)
		lastYield = time.Now()
	}
}

func engineCallAsync(this js.Value, args []js.Value) any {
	var start js.Func
	start = js.FuncOf(func(_ js.Value, callbacks []js.Value) any {
		start.Release()
		go func() {
			asyncCalls++
			result := engineCall(this, args)
			asyncCalls--
			callbacks[0].Invoke(result)
		}()
		return nil
	})
	return js.Global().Get("Promise").New(start)
}

// engineCall(method, requestJSON) は native.Engine.Call の結果を {ok, result} JSON で返す。
func engineCall(this js.Value, args []js.Value) (answer any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			answer = errorJSON(fmt.Sprintf("panic: %v", recovered))
		}
	}()
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return errorJSON("call requires a method name")
	}
	method := args[0].String()
	request := "{}"
	if len(args) >= 2 && args[1].Type() == js.TypeString && args[1].String() != "" {
		request = args[1].String()
	}
	instance, err := sharedEngine()
	if err != nil {
		return errorJSON("engine init: " + err.Error())
	}
	var result []byte
	if method == "prefetchSources" {
		paths, prepareErr := instance.SynthesisSourcePaths([]byte(request))
		err = prepareErr
		if err == nil {
			result, err = json.Marshal(paths)
		}
	} else {
		result, err = instance.Call(method, []byte(request))
	}
	if err != nil {
		return errorJSON(err)
	}
	response, err := json.Marshal(struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}{OK: true, Result: json.RawMessage(result)})
	if err != nil {
		return errorJSON("encode result: " + err.Error())
	}
	return string(response)
}
