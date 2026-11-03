# Transient control-flow signature publication

Signature resolution performed during loop flow analysis can use temporary flow types. Its ts-plus transaction is discarded rather than published or merged into an enclosing transaction, and its pending results are not associated with a restored signature. The check covers flow state both at request entry and at completion.

Independently cached descendant provenance remains available for later normal replay. In particular, cached expression checking clears the flow stack while computing its cached type, so its own provenance can remain stable even inside a transient signature request.

The architecture review identified this as a source-level correctness risk, not a reproduced incorrect emitted program. The checker regression exercises the transient transaction boundary and stable descendant replay; the integration regression checks a loop predicate across query and emit paths.
