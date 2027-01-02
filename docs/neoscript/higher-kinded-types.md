# Higher-kinded types: implementation guide

This guide explains the native higher-kinded type (HKT) implementation in neoscript. It is for compiler contributors who know TypeScript generics and can read Go. It describes the current code, not every design in the historical specifications.

Enable the feature with `experimentalHigherKindedTypes: true` in `compilerOptions`. The syntax uses ordinary TypeScript nodes, but the standard TypeScript compiler does not implement its HKT meaning. The examples below require this fork and that option.

## Mental model and supported features

A type constructor is a generic type before all of its arguments are supplied. `Array` is a unary constructor because it takes one type argument. A kind describes the number of arguments that a constructor accepts, their bounds, and their variance.

A constructor parameter such as `F extends Kind<_>` can stand for `Array`, an interface such as `Box<A>`, or a generic type alias. `F<A>` applies that unknown constructor to `A`. The checker preserves this application until substitution supplies a concrete constructor.

The implementation distinguishes these forms:

| Source form | Meaning |
| --- | --- |
| `F extends Kind<_>` | A constructor parameter with one unconstrained, invariant slot. |
| `F extends Kind<string, number>` | A constructor parameter with two bounded slots. |
| `F extends Kind<Out<_>>` | A constructor parameter whose slot is covariant. `In<_>` requests contravariance. |
| `F extends Kind<InOut<_>>` | The explicit spelling of an invariant slot, equivalent to `Kind<_>`. |
| `Functor<Array>` | A bare generic type passed as a constructor argument. |
| `Either<string, _>` | A partial constructor with a fixed first argument and one open slot. |
| `F<E, _>` | A partial constructor whose target is itself a constructor parameter. |
| `Either<Forall, _>` | A partial constructor with a quantified first argument and one open slot. |
| `F<A>` | A deferred application of a constructor parameter. |

Bare and partial constructors work as explicit type arguments, defaults, and inferred arguments. Fixed arguments can themselves be constructors, as in `EitherT<Either<number, _>, string, _>`. Classes, interfaces, type aliases, inheritance, and selected neoscript operations participate in these paths.

`_` and `Forall` have different roles. `_` is an open slot that later application fills. `Forall` creates a quantified parameter that the checker can promote into a member's generic signature. It does not add to the constructor's open arity.

The compiler cases [hktStage1.ts](../../tsc/testdata/tests/cases/compiler/hktStage1.ts), [hktStage4.ts](../../tsc/testdata/tests/cases/compiler/hktStage4.ts), and [hktConstructorArgs.ts](../../tsc/testdata/tests/cases/compiler/hktConstructorArgs.ts) cover these constructor forms. The sections below explain the conditions on their use.

## An end-to-end walkthrough

This example comes from [hktStage1.ts](../../tsc/testdata/tests/cases/compiler/hktStage1.ts):

```ts
interface Box<A> {
    value: A;
}

interface Functor<F extends Kind<_>> {
    map<A, B>(fa: F<A>, f: (a: A) => B): F<B>;
}

declare const boxFunctor: Functor<Box>;
const mappedBox = boxFunctor.map({ value: 42 }, n => String(n));
```


The checker processes it through the following stages:

1. The ordinary parser produces a type parameter whose constraint is the type reference `Kind<_>`. There is no dedicated HKT declaration node.
2. `isKindConstraintNode` recognizes that constraint when the option is enabled and no type named `Kind` resolves in scope. `getKindParametersOfTypeParameter` creates one synthetic parameter to hold the slot's bound and variance.
3. While resolving `Functor<Box>`, `getTypeArgumentNodeType` sees that the destination parameter `F` expects a constructor. It resolves `Box` in constructor mode instead of reporting missing ordinary type arguments.
4. `getTypeConstructorFromTypeNode` produces a `TypeConstructorType` for `Box`. `validateTypeConstructorArgument` accepts its unary arity and unconstrained parameter.
5. While checking the generic `Functor` declaration, the shared type-reference path represents `F<A>` and `F<B>` as `TypeApplicationType` values.
6. Instantiating `Functor<Box>` maps `F` to the concrete constructor. `instantiateHigherKindedType` applies it, so those deferred applications become ordinary `Box<A>` and `Box<B>` references.
7. Ordinary call inference selects `A` and `B`. The recorded declaration output gives `mappedBox` the type `Box<string>`.

The diagram shows representations and valid substitutions, not a fixed execution order. The checker resolves types lazily, so a deferred application can remain abstract until a later instantiation supplies a named constructor.

```mermaid
---
config:
  markdownAutoWrap: false
---
flowchart LR
    Kind["`F extends Kind&lt;_&gt;<br/>Constructor parameter F`"]
    Constructor["`Box or Either&lt;string, _&gt;<br/>TypeConstructorType`"]
    Application["`F&lt;A&gt;<br/>TypeApplicationType`"]
    Instantiate["`instantiateHigherKindedType`"]
    Applied["`Apply named constructor<br/>Ordinary concrete type`"]
    Deferred["`Keep application deferred`"]
    Output["`Node builder<br/>Declaration or display syntax`"]

    Kind -.->|Target| Application
    Constructor -->|Substitute for F| Instantiate
    Application --> Instantiate
    Instantiate -->|Named constructor| Applied
    Instantiate -->|Still abstract| Deferred
    Applied --> Output
    Deferred --> Output
```

Partial application follows the same path, but preserves an argument layout. In [hktStage4.ts](../../tsc/testdata/tests/cases/compiler/hktStage4.ts), `Monad<Either<string, _>>` stores a fixed `string` and one open slot. Applying its constructor to `number` fills that slot and produces `Either<string, number>`.

The main implementation is [hkt.go](../../tsc/internal/checker/hkt.go). Its callers in [checker.go](../../tsc/internal/checker/checker.go) connect constructor resolution, type-reference resolution, instantiation, and member resolution to the ordinary checker.

## Internal representation and ownership

The structures live in [types.go](../../tsc/internal/checker/types.go). Constructor parameters remain ordinary `TypeParameter` values, with extra kind metadata. Concrete constructors and deferred applications use separate type kinds with `TypeFlagsHigherKinded`.

| Representation | Relevant state | Invariant |
| --- | --- | --- |
| `TypeParameter` | `kindParameters`, `kindVariance`, `quantified` | A constructor parameter has kind slots. Each synthetic slot parameter carries a bound and variance. A quantified parameter is marked separately. |
| `TypeConstructorType` | `targetSymbol`, `targetType`, `fixedArguments`, `arity` | The target is a named constructor or an abstract constructor parameter. `arity` counts the open slots. |
| `TypeApplicationType` | `target`, `typeArguments` | The target is a constructor parameter. The arguments describe an application that cannot yet reduce to a concrete type. |

A bare named constructor has `fixedArguments == nil`. An explicit partial constructor has an argument slice with the target's full parameter count. A `nil` entry inside that slice denotes `_`, while non-`nil` entries denote fixed arguments, including quantified parameters.

For example, `Either<string, _>` has two entries, `[string, nil]`, but open arity one. `Either<_, string>` has the same arity and a different layout. Algorithms must preserve the positions rather than compare only the open count.

`hktState` belongs to the `Checker`. It owns arenas for constructor and application records, caches for those records, a cache for resolving constructor nodes, and state for quantification and union recursion. `getTypeConstructorKey` includes the target, open arity, and fixed-argument layout, with a distinction between a bare constructor and an explicit slice. `getTypeApplicationKey` includes the target and application arguments.

`getKindParametersOfTypeParameter` initializes kind metadata lazily. If a type parameter is a mapped clone, the function clones its target's kind slots and carries the mapper and variance into those clones. Slot bounds can therefore refer to enclosing parameters without becoming fixed to the first instantiation.

These caches and mapped parameters are checker-owned identities. Do not replace the structured representation with formatted type text. Type identity, slot layout, and mapper scope affect inference and relations even when two printed forms look similar.

## Recognition, resolution, and validation

### Contextual recognition

`Kind`, `_`, `Forall`, `Out`, `In`, and `InOut` are not a new reserved-word grammar. Their special meanings depend on where the checker encounters ordinary type-reference nodes. Recognition happens in [hkt.go](../../tsc/internal/checker/hkt.go), not in an HKT-specific binder pass.

`isKindConstraintNode` accepts a bare `Kind<...>` reference with at least one argument, with the feature enabled and no type named `Kind` in scope. `getKindConstraintNode` uses it for a type parameter's constraint. A declared or imported `Kind` retains its normal meaning, and `ns.Kind<_>` is not the special form.

`unwrapKindSlot` recognizes a single `Out<C>`, `In<C>`, or `InOut<C>` wrapper when that wrapper name does not resolve as a type. Its inner node supplies the bound. Without a recognized wrapper, the slot is invariant and its argument is the bound itself.

`isForallMarkerNode` likewise requires an unshadowed bare `Forall` in constructor-argument processing. In contrast, `isTypePlaceholderNode` recognizes the bare spelling `_` without a name-resolution test in the contexts that use it. Outside constructor mode, an ordinary type named `_` can still be used normally.

A recognized `Kind<...>` is not an ordinary value-type constraint on `F`. `getConstraintDeclaration` in [checker.go](../../tsc/internal/checker/checker.go) excludes it from ordinary constraint resolution. The separate kind metadata supplies slot bounds and variance instead.

See [hktKindRecognition.ts](../../tsc/testdata/tests/cases/compiler/hktKindRecognition.ts), [hktKindConstraintReference.ts](../../tsc/testdata/tests/cases/compiler/hktKindConstraintReference.ts), and [hktKindVariance.ts](../../tsc/testdata/tests/cases/compiler/hktKindVariance.ts) for shadowing, mapped bounds, and wrapper behavior.

### Constructor mode and application

`getTypeArgumentNodeType` selects constructor mode from the destination parameter. This distinction lets a bare generic name denote a constructor in `Functor<Box>`, while ordinary use of a generic type still follows ordinary argument and default rules. Constructor defaults also resolve in constructor mode.

`getTypeConstructorFromTypeNodeWorker` accepts a type reference or a non-`typeof` import type. It resolves a constructor parameter, or a class, interface, or type alias with type parameters. If the argument list is absent, a named constructor exposes all of its parameters.

If an explicit argument list is present, its length must equal the target's parameter count and it must contain at least one `_`. The worker resolves fixed arguments according to their destination parameters, so fixed constructor-valued arguments can nest. An open or quantified slot cannot occupy a constructor-valued parameter position.

`fillSlots` fills open positions from left to right. `applyTypeConstructor` then builds an ordinary class/interface reference, instantiates a type alias, or produces a deferred application when the target is abstract. `composeTypeConstructor` preserves this layout when substitution replaces an abstract constructor target with another partial constructor.

`instantiateHigherKindedType` handles substitution of fixed arguments, constructor targets, and application arguments. If an application's substituted target is concrete, it reduces the application. If the target is still a constructor parameter, it preserves a deferred application. An invalid substituted target produces `errorType` rather than an ordinary callable type.

### Bounds and argument validation

`validateTypeConstructorArgument` serves both reporting and silent validity queries. It compares the constructor's open arity with the required kind, recursively validates fixed constructor-valued arguments, and checks bounds and requested variance. Explicit arguments, inferred arguments, defaults, and signature relations use these checks through their respective entry points.

For an open slot, the constructor must accept the entire bound promised by the kind. A constructor whose parameter requires `number` cannot satisfy `Kind<_>`, because the unconstrained slot has an effective `unknown` bound. It can satisfy `Kind<number>`, and a constructor with an unconstrained parameter can also satisfy that narrower kind.

Fixed arguments substitute into constraints before open-slot compatibility is tested. For example, fixing the first argument of `Dependent<E, A extends E>` can give the remaining slot a usable bound. A constraint that still depends on an open parameter is rejected instead of treating that parameter's bound as its eventual argument.

The cases [hktStage2.ts](../../tsc/testdata/tests/cases/compiler/hktStage2.ts), [hktStage4Errors.ts](../../tsc/testdata/tests/cases/compiler/hktStage4Errors.ts), and [hktConstructorArgsErrors.ts](../../tsc/testdata/tests/cases/compiler/hktConstructorArgsErrors.ts) record accepted and rejected bounds. Failed overload and type-reference paths also need to visit constructor arguments, so a failed candidate does not hide unrelated type-argument errors. See [hktFailedCallTypeArgErrors.ts](../../tsc/testdata/tests/cases/compiler/hktFailedCallTypeArgErrors.ts).

## Inference deep dive

The HKT algorithms live in [hkt_inference.go](../../tsc/internal/checker/hkt_inference.go). The shared [inference.go](../../tsc/internal/checker/inference.go) dispatches to them and resolves their deferred work. Constructor inference adds evidence to the ordinary inference context rather than running an independent inference engine.

### Matching constructors and applications

`inferFromTypeConstructors` compares constructor targets, open arity, and layout through `matchingConstructorLayout`. For a concrete target, matching requires the same underlying constructor after import aliases are skipped. An abstract target can absorb a leading fixed prefix, which lets inference recover a constructor and its remaining arguments from a larger application.

`inferFromTypeApplication` matches a source against `F<A>` or a multi-argument application. It can recover constructor information from source alias metadata, an existing deferred application, or a non-tuple reference type. It uses the declared kind-slot variance when inferring the open arguments.

If the source supplies more arguments than the target application consumes, the initial candidate fixes the leading arguments and leaves the trailing arguments open. This is a fallback layout, not a search over all possible placeholder positions. Explicit constructor evidence can establish another layout.

For example, [hktPartialInference.ts](../../tsc/testdata/tests/cases/compiler/hktPartialInference.ts) supplies an `Either<string, number>` value alongside evidence for `Functor<Either<_, number>>`. The evidence makes the inferred open argument `string`, even though the fallback from the value alone leaves the final argument open.

### Delayed evidence and contextual inference

An initial partial layout must not commit the wrong arguments before other evidence arrives. `inferFromTypeApplication` records a `partialInferenceSite` and adds a constructor candidate with `InferencePriorityPartialConstructor`. The site retains the original source arguments, inference priority, variance direction, and recursion state.

`resolvePartialSites` revisits these sites after stronger evidence can select a layout. It reads the open arguments from the selected positions and infers fixed arguments against the selected layout where appropriate. Resolving an outer application can enqueue more work, so the function drains sites in a loop and deduplicates processed combinations.

The successful example above uses stronger constructor evidence to replace the trailing-slot fallback. The two inputs below show evidence priority, not a required argument order. Argument compatibility and constructor validation still apply after inference.

```mermaid
---
config:
  markdownAutoWrap: false
---
flowchart TD
    Value["`Value:<br/>Either&lt;string, number&gt;`"]
    Fallback["`Provisional F:<br/>Either&lt;string, _&gt;`"]
    Pending["`Save partialInferenceSite<br/>with original arguments`"]
    Evidence["`Evidence:<br/>Functor&lt;Either&lt;_, number&gt;&gt;`"]
    Selected["`Stronger evidence selects F:<br/>Either&lt;_, number&gt;`"]
    Replay["`resolvePartialSites<br/>Replay using selected layout`"]
    Inferred["`Open first slot gives A = string`"]

    Value --> Fallback --> Pending
    Evidence --> Selected
    Pending --> Replay
    Selected --> Replay
    Replay --> Inferred
```

`mapPartialHigherKindedInference` handles a contextual request for an inferred type while sites remain pending. It resolves a cloned inference context instead of committing another parameter's fallback layout into the original context. It writes back the requested inferred result only when the caller asks to fix that parameter.

`instantiatedBaseFor` traverses and instantiates class/interface bases when the source and target use different declarations. This lets inherited constructor evidence participate without discarding its arguments. [hktPartialInference.ts](../../tsc/testdata/tests/cases/compiler/hktPartialInference.ts) includes interface and class chains, and [hktPartialInferenceRecursion.ts](../../tsc/testdata/tests/cases/compiler/hktPartialInferenceRecursion.ts) covers recursive inference paths.

### Combining candidates and failure

`mergeConstructorCandidates` combines compatible concrete layouts rather than treating every difference as unrelated evidence. It obtains variance from the underlying constructor. Covariant fixed arguments combine with a union, contravariant fixed arguments combine with an intersection, and a consuming inference context reverses that direction.

Nested constructor arguments can require recursive merging. When an abstract wrapper hides variance, `mergeAppliedConstructorCandidates` tries candidate combinations and tests their applied types. This does not permit arbitrary merging of different targets, incompatible layouts, or unrelated fixed positions. If the constructor-specific merge returns no result, ordinary candidate selection still runs, so merge failure alone is not a diagnostic.

In [hktPartialInference.ts](../../tsc/testdata/tests/cases/compiler/hktPartialInference.ts), values with `Either<string, number>` and `Either<number, number>` provide compatible evidence for a constructor whose fixed argument combines as `string | number`. The same case also records failures for conflicting constructor symbols and layouts. [hktPartialInferenceVariance.ts](../../tsc/testdata/tests/cases/compiler/hktPartialInferenceVariance.ts) covers variance-sensitive inference.

If no inferred type or default supplies a constructor, `getInferredType` preserves the constructor parameter instead of replacing it with `unknown` or `any`. Its applications stay deferred so later argument checking can report a mismatch. After inference, `checkInferredConstructors` validates selected constructors. `checkUninferredConstructors` reports a constructor that remains unresolved at a call site outside the candidate's own declaration and substitutes an error type for recovery. Inference producing candidates is therefore not the same as accepting the call.

## Variance and type compatibility

The relation hooks live in [hkt_relater.go](../../tsc/internal/checker/hkt_relater.go) and are called from [relater.go](../../tsc/internal/checker/relater.go). Two separate questions matter: whether a constructor satisfies a kind, and whether two types that use constructors are related. Do not infer one answer from the other.

For kind satisfaction, `Kind<_>` imposes no directional variance requirement on a concrete constructor. Its invariant default instead controls the use of the unknown constructor in deferred applications. A request for `Out<_>` or `In<_>` checks the concrete constructor's measured or declared variance. Bivariant and independent concrete slots can satisfy either direction, while unmeasurable variance is rejected for a directional requirement. Forwarding another constructor parameter requires the matching declared direction.

For deferred applications, `higherKindedTypeRelatedTo` requires the same target parameter and argument count, then compares the arguments with the kind-slot variances. Thus `F<1>` can relate to `F<number>` for a covariant `F`, while a default invariant `F` does not permit that widening. Unrelated constructor parameters are not interchangeable merely because their bounds match.

For constructor records, that relation requires the same target, open arity, and placeholder positions. It compares fixed arguments with the underlying constructor's variance and handles quantified arguments separately. Import renames can denote the same target, but a new alias declaration is not automatically the same constructor identity.

The surrounding object relation is not uniformly nominal. `shouldFallbackForConcreteConstructors` permits a structural fallback under specific conditions, including compatible concrete constructor slots and no explicit outer `in`/`out` modifiers. `relateHigherKindedBaseType` preserves constructor information through declared bases, while plain anonymous objects and object literals can implement the target's members directly. The quantified-data guards still constrain these paths.

`unifyHigherKindedUnion` can combine `F<A> | F<B>` into `F<A | B>` when all constituents have the same target and arity and every slot is covariant. For multiple slots, it combines each position separately. Invariant, contravariant, and mixed-variance kinds do not take this path. Its caller, `unifyNeoscriptUnion`, runs on newly constructed, reduced, unaliased unions, not as a general normalization pass over all types.

See [hktKindVariance.ts](../../tsc/testdata/tests/cases/compiler/hktKindVariance.ts), [hktRelationSoundness.ts](../../tsc/testdata/tests/cases/compiler/hktRelationSoundness.ts), and [hktSubtypeAndAnonymousAssignability.ts](../../tsc/testdata/tests/cases/compiler/hktSubtypeAndAnonymousAssignability.ts). Their baselines distinguish abstract application rules from the structural compatibility of concrete results.

## `Forall` deep dive

`Forall` lets one constructor argument vary independently at a generic member's use. It is not a synonym for `any`, `unknown`, or `_`. The implementation creates marked parameters, binds them in signatures, and rejects operations that expose them without a binding signature.

### Parameter creation, constraints, and scope

While resolving a partial constructor, `getTypeConstructorFromTypeNodeWorker` creates a fresh `TypeParameter` for each recognized `Forall` occurrence and sets `quantified = true`. The parameter takes its initial display name from the corresponding declared parameter when available. The constructor node cache reuses the resolved result for that node.

The worker substitutes concrete fixed arguments into each quantified parameter's declared bound. If that bound still depends on an open or quantified slot, the constructor is rejected. A bound such as `B extends A` can therefore work after `A` is fixed to `string`, but not when `A` remains open.

`instantiateQuantifiedParameter` preserves the parameter if its bound does not change. Otherwise it creates or reuses a replacement keyed by the original parameter identity and instantiated bound identity. This prevents instantiations with different bounds from sharing the wrong quantified parameter.

`quantifiedScope` detects unbound quantified uses through applications, unions, intersections, mapped types, members, index signatures, and signatures. Signature type parameters establish bindings. Its visited set is reset when the binding scope changes, so sharing a type subtree does not erase a use in another scope.

The constraints and identity cases are covered by [hktForallConstraints.ts](../../tsc/testdata/tests/cases/compiler/hktForallConstraints.ts) and `TestForallConstraintIdentity` in [hkt_test.go](../../tsc/internal/checker/hkt_test.go).

### Member lifting and specialization

`liftQuantifiedMembers` collects quantified slots from constructor arguments, nested fixed constructors, and instantiated bases. For each call or construct signature that uses one of those parameters, it clones the signature and prepends the relevant parameters to its own generic parameters. It also lifts callable or constructable properties while retaining their other members and optional absence types.

This example comes from [hktForallEmitNames.ts](../../tsc/testdata/tests/cases/compiler/hktForallEmitNames.ts):

```ts
interface Either<E, A> { error: E; value: A }
interface Runner<F extends Kind<_>> { run<E>(input: F<E>): E }
declare const runner: Runner<Either<Forall, _>>;
const run = runner.run;
```

The recorded declaration type for `run` is:

```ts
<E, E_1>(input: Either<E, E_1>) => E_1
```

The first parameter comes from the quantified constructor slot. The second is the method's original parameter, renamed to avoid a display collision. The two parameters remain distinct regardless of their source or display names.

`acceptsQuantifiedSlot` permits a quantified source slot to specialize to a concrete target within its bound, but not in the identity relation. `specializeQuantifiedConstructor` applies this substitution before outer variance comparisons. The reverse direction does not turn a fixed constructor into a universally quantified one.

Specialization is not safe for every object that mentions the constructor. `liftQuantifiedMembers` marks objects whose data or index members still expose unbound quantified parameters. Relation guards reject specialization that uses those members to escape the generic-signature boundary. See [hktForallLiftingAndSoundness.ts](../../tsc/testdata/tests/cases/compiler/hktForallLiftingAndSoundness.ts) and [hktQuantifiedConstraints.ts](../../tsc/testdata/tests/cases/compiler/hktQuantifiedConstraints.ts).

### Access, copying, and type lookup

A generic accessor can bind a quantified parameter where a data property cannot. In [hktForallMemberAccess.ts](../../tsc/testdata/tests/cases/compiler/hktForallMemberAccess.ts), `cell.get<string>()` is valid, but reading or writing `cell.value` is rejected when its type contains an unbound `Forall` parameter. Unrelated properties such as `cell.label` remain usable.

For the test's `Cell` type, the quantified first argument of `Duo` follows the paths below. `E` names the fresh quantified parameter. The method can bind it through lifting, but the data property cannot.

```mermaid
---
config:
  markdownAutoWrap: false
---
flowchart TD
    Cell["`Cell&lt;Duo&lt;Forall, _&gt;&gt;<br/>Fresh quantified E`"]
    Method["`Before lifting:<br/>get(): Duo&lt;E, number&gt;`"]
    Data["`value: Duo&lt;E, number&gt;`"]
    Label["`label: string`"]
    Lifted["`Lift to generic signature:<br/>get&lt;E&gt;(): Duo&lt;E, number&gt;`"]
    Call["`cell.get&lt;string&gt;()<br/>Allowed: E is bound`"]
    Rejected["`cell.value<br/>Rejected: E is unbound`"]
    Safe["`cell.label<br/>Allowed: no quantified use`"]

    Cell --> Method --> Lifted --> Call
    Cell --> Data --> Rejected
    Cell --> Label --> Safe
```

The guards operate at several boundaries:

- `checkQuantifiedAccess` rejects unsafe property access, element access, and destructuring paths. For a direct call or construction of a callable member, it defers the decision until overload resolution selects a signature.
- The call path checks the selected signature before accepting a deferred invocation. This permits a safe generic invocation without permitting extraction of a hybrid callable value whose data members expose an unbound parameter.
- `checkQuantifiedCopy` rejects object spread or rest copies when a copied property or index signature contains an unbound parameter. Excluding the unsafe properties can make the remaining copy valid.
- `checkQuantifiedLookup` rejects a resolved type lookup whose result exposes an unbound parameter. A still-deferred indexed access is not rejected by this check until resolution exposes the result.

The source hooks are spread across [checker.go](../../tsc/internal/checker/checker.go), not confined to member lifting. The member-access case tests direct and optional access, hybrid callable members, spread/rest, generic constraints, and direct, aliased, and imported type lookups. These guards define a supported boundary, not a proof of soundness for every possible TypeScript construct.

## Declaration output, editor display, and neoscript integration

[NodeBuilderImpl](../../tsc/internal/checker/nodebuilderimpl.go) converts checker types back into syntax. Its HKT helpers live in [hkt_nodebuilder.go](../../tsc/internal/checker/hkt_nodebuilder.go). `kindConstraintToTypeNode` reconstructs `Kind<...>` constraints, and `higherKindedTypeToTypeNode` reconstructs bare constructors, partial constructors, `Forall` slots, and deferred applications.

Invariant slots can serialize without the explicit `InOut` wrapper. Synthetic signature names can change to avoid collisions. Neither spelling normalization changes the represented parameters or variance.

Declaration generation reaches the node builder through the ordinary [declaration transformer](../../tsc/internal/transformers/declarations/transform.go) and [EmitResolver](../../tsc/internal/checker/emitresolver.go). Existing-node reuse also needs HKT handling: `visitConstructorTypeArgument` and `visitHigherKindedTypeParameter` preserve markers, track actual type names, and use recovery when the existing syntax cannot represent the mapped type. The ordinary printer then prints TypeScript type-reference syntax.

HKT forms remain in `.d.ts` output when the public type requires them. Such output still requires an HKT-aware consumer for its semantics. HKT types themselves do not add a runtime representation to JavaScript, although separate neoscript annotations can cause runtime rewrites.

Hover has an explicit kind-constraint display path in [hover.go](../../tsc/internal/ls/hover.go) and `writeKindConstraint` in [neoscript_display.go](../../tsc/internal/ls/neoscript_display.go). [The language-service tests](../../tsc/internal/ls/hkt_test.go) assert kind and quantified-member hovers, signature help, and the absence of new diagnostics after declaration and hover requests. This is evidence for those operations, not a claim that every editor feature has dedicated HKT support.

The neoscript integration reuses the same constructor representation and validation:

- [neoscript_tags.go](../../tsc/internal/checker/neoscript_tags.go) recovers constructor targets while collecting relevant declaration tags.
- [neoscript_derivation.go](../../tsc/internal/checker/neoscript_derivation.go) validates inferred constructor arguments for evidence and derivation.
- [neoscript_unification.go](../../tsc/internal/checker/neoscript_unification.go) combines eligible abstract applications and handles registered unifiers with deferred-application parameters.
- [parser/neoscript.go](../../tsc/internal/parser/neoscript.go) uses the HKT option when recognizing top-level generic implicit factory declarations. This annotation path is separate from parsing HKT type syntax.

[hktNeoscriptIntegration.ts](../../tsc/testdata/tests/cases/compiler/hktNeoscriptIntegration.ts) covers fluent operations, operators, `Do`, union unification, and derivation. [neoscripttest/hkt_test.go](../../tsc/internal/neoscripttest/hkt_test.go) adds integration coverage for evidence, factories, constructor arguments, and emitted-declaration consumers. The [annotation reference](reference.md) describes the broader neoscript features.

## Limitations and deliberate boundaries

The table separates user-visible restrictions from algorithm and serialization boundaries. A restriction is not necessarily an unfinished feature. Several restrictions prevent an abstract constructor or quantified parameter from being used as an ordinary concrete type.

| Boundary | Current behavior and reason | Implementation and evidence |
| --- | --- | --- |
| Feature option and shadowing | Without the option, the checker treats these forms as ordinary TypeScript. A resolved `Kind`, `Forall`, or variance-wrapper type prevents the corresponding special recognition. No ambient declaration is required for the recognized markers. | `hktEnabled`, `isKindConstraintNode`, `isForallMarkerNode`, `unwrapKindSlot`. [hktKindFlagOff.ts](../../tsc/testdata/tests/cases/compiler/hktKindFlagOff.ts), [hktKindRecognition.ts](../../tsc/testdata/tests/cases/compiler/hktKindRecognition.ts), [hktQuantifiedConstraints.ts](../../tsc/testdata/tests/cases/compiler/hktQuantifiedConstraints.ts). |
| Legacy syntax | `F<_>` in a parameter declaration is rejected. The supported declaration syntax is `F extends Kind<_>`. | Ordinary parser. [hktLegacySyntax.ts](../../tsc/testdata/tests/cases/compiler/hktLegacySyntax.ts). |
| Constructor targets | Resolution accepts named generic classes, interfaces, aliases, and constructor parameters through type references or non-`typeof` import types. There is no inline type-lambda form in this path. | `getTypeConstructorFromTypeNodeWorker`, `getConstructorParameters`. [hktStage1Errors.ts](../../tsc/testdata/tests/cases/compiler/hktStage1Errors.ts), [hktImportTypeConstructorArg.ts](../../tsc/testdata/tests/cases/compiler/hktImportTypeConstructorArg.ts). |
| Partial layouts and defaults | An explicit partial argument list must supply the full target layout and leave at least one `_`. Missing trailing positions are not filled from defaults in this constructor form. | `getTypeConstructorFromTypeNodeWorker`. [hktStage4Errors.ts](../../tsc/testdata/tests/cases/compiler/hktStage4Errors.ts). |
| Higher-order slots | Constructor-valued parameters can be fixed arguments, but `_` and `Forall` cannot leave such a parameter abstract in a partial constructor. `Kind<Kind<_>>` does not declare a higher-order kind. | Constructor resolution and validation. [hktConstructorArgsErrors.ts](../../tsc/testdata/tests/cases/compiler/hktConstructorArgsErrors.ts), [hktForallConstraints.ts](../../tsc/testdata/tests/cases/compiler/hktForallConstraints.ts). |
| Dependent bounds | Fixed arguments can resolve dependencies. Remaining open-slot dependencies, and quantified bounds that still depend on open or quantified slots, are rejected. | `validateTypeConstructorArgument`, `getTypeConstructorFromTypeNodeWorker`. [hktStage4Errors.ts](../../tsc/testdata/tests/cases/compiler/hktStage4Errors.ts), [hktForallConstraints.ts](../../tsc/testdata/tests/cases/compiler/hktForallConstraints.ts). |
| Constructor inference | The value-only partial fallback leaves trailing slots open. The algorithm uses stronger layout evidence but does not search every possible partial layout or synthesize an arbitrary type function. | `inferFromTypeApplication`, `resolvePartialSites`. [hktPartialInference.ts](../../tsc/testdata/tests/cases/compiler/hktPartialInference.ts). |
| Bare constructor parameters | A parameter `F extends Kind<_>` cannot be used as an ordinary value type `F`. Apply it or pass it to another constructor parameter. | Type-reference arity checking. [hktStage1Errors.ts](../../tsc/testdata/tests/cases/compiler/hktStage1Errors.ts). |
| Quantified data | Generic signatures can bind quantified parameters. Data access, copying, lookup, or specialization that exposes an unbound parameter is rejected. | `quantifiedScope` and the access/copy/lookup and relation guards. [hktForallMemberAccess.ts](../../tsc/testdata/tests/cases/compiler/hktForallMemberAccess.ts), [hktForallLiftingAndSoundness.ts](../../tsc/testdata/tests/cases/compiler/hktForallLiftingAndSoundness.ts). |
| Abstract union combination | Only matching deferred applications with entirely covariant slots combine through this path, and only at eligible union construction sites. | `unifyHigherKindedUnion`, `unifyNeoscriptUnion`. [hktKindVariance.ts](../../tsc/testdata/tests/cases/compiler/hktKindVariance.ts). |
| Internal serialization fallback | The node builder emits `any` for a `TypeApplicationType` whose target is not a type parameter. This is an internal fallback, not a promise to serialize arbitrary application targets precisely. | `higherKindedTypeToTypeNode` in [hkt_nodebuilder.go](../../tsc/internal/checker/hkt_nodebuilder.go). |

This guide does not establish performance bounds, formal soundness, or exhaustive support for editor operations and external tools. The use of ordinary TypeScript syntax does not imply that another compiler implements the semantics. Consult current tests before extending a claim beyond the cases documented here.

## Source navigation and regression tests

Start with [hkt.go](../../tsc/internal/checker/hkt.go) and [types.go](../../tsc/internal/checker/types.go) for recognition and representation. Follow their callers into the shared checker, inference, relater, and node builder when changing behavior. A change to a shared hook can affect ordinary TypeScript even if its new branch is feature-gated.

The regression coverage is organized as follows:

| Area | Cases or test entry points |
| --- | --- |
| Basic use, resolution, and aliases | `hktStage1`, `hktStage2`, `hktConstructorResolution`, `hktTransparentAlias`, `hktImportTypeConstructorArg`. |
| Partial and nested constructors | `hktStage4`, `hktStage4Errors`, `hktConstructorArgs`, `hktConstructorArgsErrors`, `hktConstructorArgsMerge`. |
| Inference and candidate merging | `hktStage3`, `hktPartialInference`, `hktPartialInferenceRecursion`, `hktPartialInferenceVariance`, `hktDeferredConstructorMerge`. |
| Variance, relations, and diagnostics | `hktKindVariance`, `hktRelationSoundness`, `hktSignatureCompatibility`, `hktSubtypeAndAnonymousAssignability`, `hktFailedCallTypeArgErrors`. |
| Quantification | `hktQuantifiedConstraints`, `hktForallConstraints`, `hktForallLiftingAndSoundness`, `hktForallMemberAccess`, `hktForallOptional`, `hktForallEmitNames`, `TestForallConstraintIdentity`. |
| Editor and integration behavior | `TestHigherKindedTypes`, `TestHigherKindedTypesDiagnosticsAfterDeclarationAndHover`, and the tests in `neoscripttest/hkt_test.go`. |

Compiler inputs live in [tests/cases/compiler](../../tsc/testdata/tests/cases/compiler/). Reference baselines live in [baselines/reference/compiler](../../tsc/testdata/baselines/reference/compiler/). The `.types` files record inferred types, `.errors.txt` files record diagnostics, and `.js` baselines can contain both JavaScript and declaration output. Some cases vary the option values and deliberately include errors, so read the baseline rather than treating every statement in a case as an accepted example.

Run the HKT compiler cases from the repository root with:

```sh
go -C ./tsc test -run='TestLocal/hkt' ./internal/testrunner
```

Run the focused checker and language-service tests with:

```sh
go -C ./tsc test -run='TestForallConstraintIdentity' ./internal/checker
go -C ./tsc test -run='TestHigherKindedTypes' ./internal/ls
```

Run the integration package when changing HKT interactions with neoscript or declaration consumers:

```sh
go -C ./tsc test ./internal/neoscripttest
```

Compiler tests write local results below `tsc/testdata/baselines/local`. Compare them with the reference baselines before accepting any change. [CONTRIBUTING.md](../../CONTRIBUTING.md) describes the baseline workflow and broader validation commands.
