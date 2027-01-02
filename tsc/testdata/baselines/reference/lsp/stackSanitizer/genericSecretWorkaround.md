Test name: `TestSanitizedStackTraceDefeatsVSCodeGenericSecretRegex`

# Unsanitized input:

````
goroutine 7 [running]:
runtime/debug.Stack()
	runtime/debug/stack.go:26 +0x5e
github.com/0x706b/neoscript/tsc/cmd/tsc.runMain()
	github.com/0x706b/neoscript/tsc/cmd/tsc/main.go:17 +0x20
github.com/0x706b/neoscript/tsc/internal/ls.(*LanguageService).getSignatureHelp(0x1)
	github.com/0x706b/neoscript/tsc/internal/ls/signature.go:42 +0x10
github.com/0x706b/neoscript/tsc/internal/ls.LookupKey(0x2)
	github.com/0x706b/neoscript/tsc/internal/ls/keys.go:7 +0x10
github.com/0x706b/neoscript/tsc/internal/ls.validateToken(0x3)
	github.com/0x706b/neoscript/tsc/internal/ls/token.go:9 +0x10
github.com/0x706b/neoscript/tsc/internal/ls.signRequest(0x4)
	github.com/0x706b/neoscript/tsc/internal/ls/sig.go:11 +0x10
github.com/0x706b/neoscript/tsc/internal/ls.setPwd(0x5)
	github.com/0x706b/neoscript/tsc/internal/ls/pwd.go:13 +0x10
````

# Sanitized output:

````
(REDACTED FRAME)
	(REDACTED FRAME)
neoscript|>tsc|>cmd|>tsc.runMain()
	neoscript|>tsc|>cmd|>tsc|>main.go:17
neoscript|>tsc|>internal|>ls.(*LanguageService).getSignatureHelp()
	neoscript|>tsc|>internal|>ls|>signatureX_X.go:42
neoscript|>tsc|>internal|>ls.LookupKeyX_X()
	neoscript|>tsc|>internal|>ls|>keys.go:7
neoscript|>tsc|>internal|>ls.validateTokenX_X()
	neoscript|>tsc|>internal|>ls|>tokenX_X.go:9
neoscript|>tsc|>internal|>ls.signRequest()
	neoscript|>tsc|>internal|>ls|>sigX_X.go:11
neoscript|>tsc|>internal|>ls.setPwdX_X()
	neoscript|>tsc|>internal|>ls|>pwdX_X.go:13
````
