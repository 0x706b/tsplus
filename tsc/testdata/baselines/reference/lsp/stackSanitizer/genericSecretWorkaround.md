Test name: `TestSanitizedStackTraceDefeatsVSCodeGenericSecretRegex`

# Unsanitized input:

````
goroutine 7 [running]:
runtime/debug.Stack()
	runtime/debug/stack.go:26 +0x5e
github.com/0x706b/tsplus/tsc/cmd/tsc.runMain()
	github.com/0x706b/tsplus/tsc/cmd/tsc/main.go:17 +0x20
github.com/0x706b/tsplus/tsc/internal/ls.(*LanguageService).getSignatureHelp(0x1)
	github.com/0x706b/tsplus/tsc/internal/ls/signature.go:42 +0x10
github.com/0x706b/tsplus/tsc/internal/ls.LookupKey(0x2)
	github.com/0x706b/tsplus/tsc/internal/ls/keys.go:7 +0x10
github.com/0x706b/tsplus/tsc/internal/ls.validateToken(0x3)
	github.com/0x706b/tsplus/tsc/internal/ls/token.go:9 +0x10
github.com/0x706b/tsplus/tsc/internal/ls.signRequest(0x4)
	github.com/0x706b/tsplus/tsc/internal/ls/sig.go:11 +0x10
github.com/0x706b/tsplus/tsc/internal/ls.setPwd(0x5)
	github.com/0x706b/tsplus/tsc/internal/ls/pwd.go:13 +0x10
````

# Sanitized output:

````
(REDACTED FRAME)
	(REDACTED FRAME)
tsplus|>tsc|>cmd|>tsc.runMain()
	tsplus|>tsc|>cmd|>tsc|>main.go:17
tsplus|>tsc|>internal|>ls.(*LanguageService).getSignatureHelp()
	tsplus|>tsc|>internal|>ls|>signatureX_X.go:42
tsplus|>tsc|>internal|>ls.LookupKeyX_X()
	tsplus|>tsc|>internal|>ls|>keys.go:7
tsplus|>tsc|>internal|>ls.validateTokenX_X()
	tsplus|>tsc|>internal|>ls|>tokenX_X.go:9
tsplus|>tsc|>internal|>ls.signRequest()
	tsplus|>tsc|>internal|>ls|>sigX_X.go:11
tsplus|>tsc|>internal|>ls.setPwdX_X()
	tsplus|>tsc|>internal|>ls|>pwdX_X.go:13
````
