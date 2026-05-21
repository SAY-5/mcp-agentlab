"""Recursive-descent parser for arithmetic expressions.

Grammar:
    expr   = term (('+' | '-') term)*
    term   = factor (('*' | '/' | '%') factor)*       # '*' must not be part of '**'
    factor = unary ('**' factor)?                     # right-assoc
    unary  = ('+' | '-')? primary
    primary= number | '(' expr ')'

No identifiers, no calls. Division by zero is a ParseError.
"""

from __future__ import annotations

from dataclasses import dataclass


class ParseError(ValueError):
    pass


@dataclass
class _Tokenizer:
    src: str
    pos: int = 0

    def _skip_ws(self) -> None:
        while self.pos < len(self.src) and self.src[self.pos].isspace():
            self.pos += 1

    def peek(self) -> str:
        self._skip_ws()
        if self.pos >= len(self.src):
            return ""
        return self.src[self.pos]

    def peek2(self) -> str:
        self._skip_ws()
        if self.pos + 1 >= len(self.src):
            return ""
        return self.src[self.pos : self.pos + 2]

    def eat(self, ch: str) -> bool:
        if self.peek() == ch:
            self.pos += 1
            return True
        return False

    def eat2(self, two: str) -> bool:
        if self.peek2() == two:
            self.pos += 2
            return True
        return False

    def read_number(self) -> float:
        self._skip_ws()
        start = self.pos
        if self.pos < len(self.src) and self.src[self.pos].isdigit():
            while self.pos < len(self.src) and self.src[self.pos].isdigit():
                self.pos += 1
            if self.pos < len(self.src) and self.src[self.pos] == ".":
                self.pos += 1
                while self.pos < len(self.src) and self.src[self.pos].isdigit():
                    self.pos += 1
            if self.pos < len(self.src) and self.src[self.pos] in "eE":
                self.pos += 1
                if self.pos < len(self.src) and self.src[self.pos] in "+-":
                    self.pos += 1
                while self.pos < len(self.src) and self.src[self.pos].isdigit():
                    self.pos += 1
            try:
                return float(self.src[start : self.pos])
            except ValueError as exc:
                raise ParseError(f"bad number: {self.src[start : self.pos]!r}") from exc
        raise ParseError(f"expected number at position {self.pos}")


def _parse_expr(t: _Tokenizer) -> float:
    left = _parse_term(t)
    while True:
        if t.eat("+"):
            left = left + _parse_term(t)
        elif t.eat("-"):
            left = left - _parse_term(t)
        else:
            break
    return left


def _parse_term(t: _Tokenizer) -> float:
    left = _parse_factor(t)
    while True:
        # Make sure we do not eat the first '*' of '**' here; factor handled it.
        nxt2 = t.peek2()
        nxt = t.peek()
        if nxt == "*" and nxt2 != "**":
            t.eat("*")
            left = left * _parse_factor(t)
        elif nxt == "/":
            t.eat("/")
            right = _parse_factor(t)
            if right == 0:
                raise ParseError("division by zero")
            left = left / right
        elif nxt == "%":
            t.eat("%")
            right = _parse_factor(t)
            if right == 0:
                raise ParseError("modulo by zero")
            left = left % right
        else:
            break
    return left


def _parse_factor(t: _Tokenizer) -> float:
    base = _parse_unary(t)
    if t.eat2("**"):
        exp = _parse_factor(t)  # right-assoc
        return float(base**exp)
    return base


def _parse_unary(t: _Tokenizer) -> float:
    if t.eat("+"):
        return _parse_unary(t)
    if t.eat("-"):
        return -_parse_unary(t)
    return _parse_primary(t)


def _parse_primary(t: _Tokenizer) -> float:
    if t.eat("("):
        v = _parse_expr(t)
        if not t.eat(")"):
            raise ParseError("missing closing paren")
        return v
    return t.read_number()


def evaluate(expr: str) -> float:
    if not expr.strip():
        raise ParseError("empty expression")
    t = _Tokenizer(expr)
    v = _parse_expr(t)
    if t.peek():
        raise ParseError(f"unexpected trailing input at position {t.pos}: {t.src[t.pos :]!r}")
    return v
