Test name: `TestSanitizedDebugStackTraceCompletionsRequest`

# Unsanitized input:

````
goroutine 1196 [running]:
runtime/debug.Stack()
        /usr/local/go/src/runtime/debug/stack.go:26 +0x8e
github.com/0x706b/tsplus/tsc/internal/lsp.(*Server).recover(0xc0001dae08, {0x14bc418, 0xc00bc60960}, 0xc00baf16e0)
        /workspaces/tsplus/tsc/internal/lsp/server.go:777 +0x65
panic({0x1077b40?, 0x1abcb70?})
        /usr/local/go/src/runtime/panic.go:783 +0x136
github.com/0x706b/tsplus/tsc/internal/ls.(*LanguageService).getCompletionData.func15()
        /workspaces/tsplus/tsc/internal/ls/completions.go:1303 +0xfa
github.com/0x706b/tsplus/tsc/internal/ls.(*LanguageService).getCompletionData.func18()
        /workspaces/tsplus/tsc/internal/ls/completions.go:1548 +0x2df
github.com/0x706b/tsplus/tsc/internal/ls.(*LanguageService).getCompletionData(0xc004b08240, {0x14bc418, 0xc00bc60a20}, 0xc0069ef908, 0xc000272008, 0x1b, 0xc002b28e00)
        /workspaces/tsplus/tsc/internal/ls/completions.go:1581 +0x2b92
github.com/0x706b/tsplus/tsc/internal/ls.(*LanguageService).getCompletionsAtPosition(0xc004b08240, {0x14bc418, 0xc00bc60a20}, 0xc000272008, 0x1b, 0x0)
        /workspaces/tsplus/tsc/internal/ls/completions.go:347 +0x690
github.com/0x706b/tsplus/tsc/internal/ls.(*LanguageService).ProvideCompletion(0xc004b08240, {0x14bc418, 0xc00bc60a20}, {0xc0092e02a0, 0x28}, {0x2, 0x4}, 0xc004580c30)
        /workspaces/tsplus/tsc/internal/ls/completions.go:47 +0x207
github.com/0x706b/tsplus/tsc/internal/lsp.(*Server).handleCompletion(0xc0001dae08, {0x14bc418, 0xc00bc60960}, 0xc004b08240, 0xc00baf14d0)
        /workspaces/tsplus/tsc/internal/lsp/server.go:1102 +0xe5
github.com/0x706b/tsplus/tsc/internal/lsp.registerLanguageServiceWithAutoImportsRequestHandler[...].func1({0x14bc418, 0xc00bc60960}, 0xc00baf16e0)
        /workspaces/tsplus/tsc/internal/lsp/server.go:682 +0x32a
github.com/0x706b/tsplus/tsc/internal/lsp.(*Server).handleRequestOrNotification(0xc0001dae08, {0x14bc418, 0xc00bc60960}, 0xc00baf16e0)
        /workspaces/tsplus/tsc/internal/lsp/server.go:531 +0x11e
github.com/0x706b/tsplus/tsc/internal/lsp.(*Server).dispatchLoop.func1()
        /workspaces/tsplus/tsc/internal/lsp/server.go:414 +0x65
created by github.com/0x706b/tsplus/tsc/internal/lsp.(*Server).dispatchLoop in goroutine 19
        /workspaces/tsplus/tsc/internal/lsp/server.go:438 +0x60
````

# Sanitized output:

````
(REDACTED FRAME)
        (REDACTED FRAME)
tsplus|>tsc|>internal|>lsp.(*Server).recover()
        tsplus|>tsc|>internal|>lsp|>server.go:777
(REDACTED FRAME)
        (REDACTED FRAME)
tsplus|>tsc|>internal|>ls.(*LanguageService).getCompletionData.func15()
        tsplus|>tsc|>internal|>ls|>completions.go:1303
tsplus|>tsc|>internal|>ls.(*LanguageService).getCompletionData.func18()
        tsplus|>tsc|>internal|>ls|>completions.go:1548
tsplus|>tsc|>internal|>ls.(*LanguageService).getCompletionData()
        tsplus|>tsc|>internal|>ls|>completions.go:1581
tsplus|>tsc|>internal|>ls.(*LanguageService).getCompletionsAtPosition()
        tsplus|>tsc|>internal|>ls|>completions.go:347
tsplus|>tsc|>internal|>ls.(*LanguageService).ProvideCompletion()
        tsplus|>tsc|>internal|>ls|>completions.go:47
tsplus|>tsc|>internal|>lsp.(*Server).handleCompletion()
        tsplus|>tsc|>internal|>lsp|>server.go:1102
tsplus|>tsc|>internal|>lsp.registerLanguageServiceWithAutoImportsRequestHandler[...].func1()
        tsplus|>tsc|>internal|>lsp|>server.go:682
tsplus|>tsc|>internal|>lsp.(*Server).handleRequestOrNotification()
        tsplus|>tsc|>internal|>lsp|>server.go:531
tsplus|>tsc|>internal|>lsp.(*Server).dispatchLoop.func1()
        tsplus|>tsc|>internal|>lsp|>server.go:414
tsplus|>tsc|>internal|>lsp.(*Server).dispatchLoop
        tsplus|>tsc|>internal|>lsp|>server.go:438
````
