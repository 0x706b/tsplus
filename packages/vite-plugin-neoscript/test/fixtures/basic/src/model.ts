/** @@ type Box */
export interface Box {
    readonly value: number;
}

/** @@ type Evidence */
export interface Evidence<A> {
    readonly label: A;
}

export function need(/** @@ auto */ e: Evidence<string>): string {
    return e.label;
}

/** @@ macro identity */
export function identity<A>(a: A): A {
    return a;
}
