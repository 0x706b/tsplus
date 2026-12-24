package ls

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/ls/lsconv"
	"github.com/microsoft/TypeScript/tsc/internal/lsp/lsproto"
)

func TestHigherKindedTypes(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `
interface /*decl*/Kinds<F extends Kind<_>, G extends Kind<_, _>, /*param*/H extends Kind<string>> {}
interface /*variance*/Variance<F extends Kind<Out<_>>, G extends Kind<In<_>>, H extends Kind<Out<number>>, I extends Kind<InOut<_>>> {}
function choose<F extends Kind<Out<_>>>(a: F<string>, b: F<number>, flag: boolean) {
    const /*union*/result = flag ? a : b;
    return result;
}
declare function use<F extends Kind<_>>(value: F<number>): void;
interface Box<A> { value: A }
interface Either<E, A> { error: E; value: A }
interface Monad<F extends Kind<_>> { pure<A>(a: A): F<A>; flatMap<A, B>(a: F<A>, f: (a: A) => F<B>): F<B> }
interface IO<R, E, A> { env: R; error: E; value: A }
interface MonadExcept<F extends Kind<_, _>> extends Monad<F<Forall, _>> {}
declare const io: MonadExcept<IO<Forall, _, _>>;
io./*flatMap*/flatMap;
interface Runner<F extends Kind<_>> { run<E>(input: F<E>): E }
declare const runner: Runner<Either<Forall, _>>;
runner./*run*/run;
interface /*bound*/Bound<T extends Monad<Either<Forall, _>>> {}
declare const /*instance*/instance: Monad<Either<Forall, _>>;
use</*call*/Box>({ value: 1 });
`}, &core.CompilerOptions{ExperimentalHigherKindedTypes: core.TSTrue})
	file := f.markers["decl"].file
	if ds := f.l.program.GetSyntacticDiagnostics(t.Context(), file); len(ds) != 0 {
		t.Fatalf("syntax diagnostics: %v", ds)
	}
	uri := lsconv.FileNameToDocumentURI(file.FileName())
	position := func(name string) lsproto.Position {
		pos, _ := f.l.converters.ToLSPPosition(file, core.TextPos(f.markers[name].pos))
		return pos
	}
	for name, want := range map[string]string{
		"decl":     "Kinds<F extends Kind<_>, G extends Kind<_, _>, H extends Kind<string>>",
		"param":    "(type parameter) H extends Kind<string>",
		"variance": "Variance<F extends Kind<Out<_>>, G extends Kind<In<_>>, H extends Kind<Out<number>>, I extends Kind<_>>",
		"union":    "const result: F<string | number>",
		"flatMap":  "flatMap<R, Forall, A, B>(a: IO<R, Forall, A>, f: (a: A) => IO<R, Forall, B>): IO<R, Forall, B>",
		"run":      "run<E, E_1>(input: Either<E, E_1>): E_1",
		"bound":    "T extends Monad<Either<Forall, _>>",
		"instance": "const instance: Monad<Either<Forall, _>>",
	} {
		response, err := f.l.ProvideHover(t.Context(), &lsproto.HoverParams{
			TextDocument: lsproto.TextDocumentIdentifier{Uri: uri}, Position: position(name),
		})
		if err != nil || response.Hover == nil {
			t.Fatalf("hover at %s: %v", name, err)
		}
		if got := response.Hover.Contents.MarkupContent.Value; !strings.Contains(got, want) {
			t.Errorf("hover at %s: got %q, want %q", name, got, want)
		}
	}
	response, err := f.l.ProvideSignatureHelp(t.Context(), uri, position("call"), nil)
	if err != nil || response.SignatureHelp == nil || len(response.SignatureHelp.Signatures) == 0 {
		t.Fatalf("missing signature help: %v", err)
	}
	if got := response.SignatureHelp.Signatures[0].Label; !strings.Contains(got, "use<F extends Kind<_>>") {
		t.Errorf("signature help: %q", got)
	}
}

func TestHigherKindedTypesDiagnosticsAfterDeclarationAndHover(t *testing.T) {
	t.Parallel()
	f := newNavigationFixture(t, map[string]string{"/main.ts": `
export type Either<E, A> = { _tag: "Left"; left: E } | { _tag: "Right"; right: A };
export interface Functor<F extends Kind<_>> {
	map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}
export type EitherT<F extends Kind<_>, E, A> = F<Either<E, A>>;

export function /*fn*/bimap<F extends Kind<_>>(F: Functor<F>) {
	return <E, A, E1, B>(f: (e: E) => E1, g: (a: A) => B): ((self: EitherT<F, E, A>) => EitherT<F, E1, B>) =>
		(self) => F.map(self, (e): Either<E1, B> => e._tag === "Left" ? { _tag: "Left", left: f(e.left) } : { _tag: "Right", right: g(e.right) });
}

export type Box<A> = { value: A };
export function /*bareDefault*/boxIdentity() {
	return <F extends Kind<_> = Box>(x: F<number>): F<number> => x;
}
export function /*partialDefault*/eitherIdentity() {
	return <F extends Kind<_> = Either<string, _>>(x: F<number>): F<number> => x;
}

export function /*partial*/wrap<E>() {
	return <A>(x: EitherT<Either<E, _>, E, A>): EitherT<Either<E, _>, E, A> => x;
}
`}, &core.CompilerOptions{
		ExperimentalHigherKindedTypes: core.TSTrue,
		Declaration:                   core.TSTrue,
		Strict:                        core.TSTrue,
	})
	file := f.markers["fn"].file
	uri := lsconv.FileNameToDocumentURI(file.FileName())
	assertNoDiagnostics := func(stage string) {
		t.Helper()
		resp, err := f.l.ProvideDiagnostics(t.Context(), uri)
		if err != nil {
			t.Fatalf("%s: ProvideDiagnostics error: %v", stage, err)
		}
		if items := resp.FullDocumentDiagnosticReport.Items; len(items) != 0 {
			for _, item := range items {
				t.Logf("%s: %s", stage, item.AsString())
			}
			t.Fatalf("%s: expected 0 diagnostics, got %d", stage, len(items))
		}
	}
	assertNoDiagnostics("initial")
	assertNoDiagnostics("after declaration emit")

	for _, name := range []string{"fn", "partial", "bareDefault", "partialDefault"} {
		pos, _ := f.l.converters.ToLSPPosition(file, core.TextPos(f.markers[name].pos))
		hover, err := f.l.ProvideHover(t.Context(), &lsproto.HoverParams{
			TextDocument: lsproto.TextDocumentIdentifier{Uri: uri},
			Position:     pos,
		})
		if err != nil || hover.Hover == nil {
			t.Fatalf("hover at %s: %v", name, err)
		}
	}
	assertNoDiagnostics("after hover")
}
