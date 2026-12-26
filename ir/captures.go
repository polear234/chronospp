package ir

import "sort"

// collectLitCaptures computes the free local variables of a function literal.
// Globals are accessed directly, and variables owned by the literal itself are
// locals. Captures required by nested literals are propagated to the enclosing
// literal so it can pass the same cells down at closure creation time.
func collectLitCaptures(lit *FunctionLit) []*Var {
	refs := map[*Var]bool{}
	for _, st := range lit.Body {
		walkStmtRefs(st, refs)
	}
	for _, st := range lit.Alternative {
		walkStmtRefs(st, refs)
	}
	out := make([]*Var, 0, len(refs))
	for v := range refs {
		if v == nil || v.Global || v.Owner == lit.Name {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func walkStmtRefs(st Stmt, refs map[*Var]bool) {
	switch s := st.(type) {
	case *LetStmt:
		walkExprRefs(s.Value, refs)
	case *ExprStmt:
		walkExprRefs(s.X, refs)
	case *ThrowStmt:
		walkExprRefs(s.Value, refs)
	case *TryStmt:
		for _, c := range s.Try {
			walkStmtRefs(c, refs)
		}
		for _, c := range s.Catch {
			walkStmtRefs(c, refs)
		}
		for _, c := range s.Finally {
			walkStmtRefs(c, refs)
		}
	case *TransactionStmt:
		for _, c := range s.Body {
			walkStmtRefs(c, refs)
		}
	case *IfStmt:
		walkExprRefs(s.Cond, refs)
		for _, c := range s.Then {
			walkStmtRefs(c, refs)
		}
		for _, c := range s.Else {
			walkStmtRefs(c, refs)
		}
	case *WhileStmt:
		walkExprRefs(s.Cond, refs)
		for _, c := range s.Body {
			walkStmtRefs(c, refs)
		}
		for _, c := range s.Else {
			walkStmtRefs(c, refs)
		}
	case *ForRangeStmt:
		walkExprRefs(s.Start, refs)
		walkExprRefs(s.End, refs)
		walkExprRefs(s.Step, refs)
		for _, c := range s.Body {
			walkStmtRefs(c, refs)
		}
		for _, c := range s.Else {
			walkStmtRefs(c, refs)
		}
	case *ForEachStmt:
		walkExprRefs(s.Iterable, refs)
		for _, c := range s.Body {
			walkStmtRefs(c, refs)
		}
		for _, c := range s.Else {
			walkStmtRefs(c, refs)
		}
	case *ReturnStmt:
		walkExprRefs(s.Value, refs)
	case *MatchStmt:
		walkExprRefs(s.Value, refs)
		for _, c := range s.Cases {
			walkExprRefs(c.Cond, refs)
			for _, st := range c.Body {
				walkStmtRefs(st, refs)
			}
		}
		for _, st := range s.Default {
			walkStmtRefs(st, refs)
		}
	}
}

func walkExprRefs(e Expr, refs map[*Var]bool) {
	switch x := e.(type) {
	case *Ident:
		if x.Var != nil {
			refs[x.Var] = true
		}
	case *UnknownIdent:
		if x.ThisVar != nil {
			refs[x.ThisVar] = true
		}
	case *ShadowedIdent:
		if x.Var != nil {
			refs[x.Var] = true
		}
	case *PointerOf:
		if x.Var != nil {
			refs[x.Var] = true
		}
	case *Deref:
		walkExprRefs(x.X, refs)
	case *Unary:
		walkExprRefs(x.X, refs)
	case *Binary:
		walkExprRefs(x.L, refs)
		walkExprRefs(x.R, refs)
	case *Call:
		if x.Callee != nil {
			walkExprRefs(x.Callee, refs)
		}
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *Assign:
		if x.Var != nil {
			refs[x.Var] = true
		}
		walkExprRefs(x.Value, refs)
	case *CellMethodCall:
		if x.Var != nil {
			refs[x.Var] = true
		}
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *CellProperty:
		if x.Var != nil {
			refs[x.Var] = true
		}
	case *WithSnapshotExpr:
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *TimelineExpr:
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *MarkCreateExpr:
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *RestoreExpr:
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *DiffExpr:
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *StartExpr:
		for _, t := range x.Tasks {
			if t.Fn != nil {
				walkExprRefs(t.Fn, refs)
			}
			if t.Named != nil {
				walkExprRefs(t.Named, refs)
			}
			if t.Else != nil {
				walkExprRefs(t.Else, refs)
			}
		}
		for _, st := range x.Else {
			walkStmtRefs(st, refs)
		}
	case *CloseExpr:
		if x.Arg != nil {
			walkExprRefs(x.Arg, refs)
		}
	case *StartTimeExpr:
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *TaskPrintExpr:
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *CompoundAssign:
		if x.Var != nil {
			refs[x.Var] = true
		}
		walkExprRefs(x.Value, refs)
	case *PointerAssign:
		walkExprRefs(x.Ptr, refs)
		walkExprRefs(x.Value, refs)
	case *PointerCompoundAssign:
		walkExprRefs(x.Ptr, refs)
		walkExprRefs(x.Value, refs)
	case *ArrayLit:
		for _, el := range x.Elems {
			walkExprRefs(el, refs)
		}
	case *HashLit:
		for _, p := range x.Pairs {
			walkExprRefs(p.Key, refs)
			walkExprRefs(p.Value, refs)
		}
	case *Index:
		walkExprRefs(x.Left, refs)
		walkExprRefs(x.Index, refs)
		walkExprRefs(x.Upper, refs)
	case *IndexAssign:
		walkExprRefs(x.Left, refs)
		walkExprRefs(x.Index, refs)
		walkExprRefs(x.Value, refs)
	case *IndexCompoundAssign:
		walkExprRefs(x.Left, refs)
		walkExprRefs(x.Index, refs)
		walkExprRefs(x.Value, refs)
	case *MethodCall:
		walkExprRefs(x.Obj, refs)
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *FunctionLit:
		// Do not look into the nested body directly; only its already-computed
		// captures matter to the enclosing literal.
		for _, v := range x.Captures {
			refs[v] = true
		}
	case *NewExpr:
		walkExprRefs(x.Class, refs)
		for _, a := range x.Args {
			walkExprRefs(a, refs)
		}
	case *Property:
		walkExprRefs(x.Obj, refs)
	case *PropertyAssign:
		walkExprRefs(x.Obj, refs)
		walkExprRefs(x.Value, refs)
	case *PropertyCompoundAssign:
		walkExprRefs(x.Obj, refs)
		walkExprRefs(x.Value, refs)
	case *MatchExpr:
		walkExprRefs(x.Value, refs)
		for _, c := range x.Cases {
			walkExprRefs(c.Cond, refs)
			for _, st := range c.Body {
				walkStmtRefs(st, refs)
			}
		}
		for _, st := range x.Default {
			walkStmtRefs(st, refs)
		}
	case *BuiltinModuleExpr:
		// No variable references; the value is created by the runtime.
	case *TypeCoerceExpr:
		walkExprRefs(x.Value, refs)
	case *StreamPrintExpr:
		if x.StreamVar != nil {
			refs[x.StreamVar] = true
		}
		if x.Prefix != nil {
			walkExprRefs(x.Prefix, refs)
		}
		if x.Value != nil {
			walkExprRefs(x.Value, refs)
		}
	case *StreamInputExpr:
		if x.StreamVar != nil {
			refs[x.StreamVar] = true
		}
		if x.Var != nil {
			refs[x.Var] = true
		}
	case *ModuleLit:
		// The module entry is isolated; it captures no variables from the
		// importing environment.
	case *ModuleCreateExpr:
		for _, e := range x.Exports {
			if e.Var != nil {
				refs[e.Var] = true
			}
		}
	case *SuperGet:
		if x.ThisVar != nil {
			refs[x.ThisVar] = true
		}
		if x.SuperVar != nil {
			refs[x.SuperVar] = true
		}
	case *SuperAssign:
		if x.ThisVar != nil {
			refs[x.ThisVar] = true
		}
		if x.SuperVar != nil {
			refs[x.SuperVar] = true
		}
		walkExprRefs(x.Value, refs)
	case *ClassLit:
		walkExprRefs(x.Super, refs)
		for _, ref := range x.Interfaces {
			if ref.Value != nil {
				walkExprRefs(ref.Value, refs)
			}
		}
		for _, p := range x.Properties {
			walkExprRefs(p.Value, refs)
		}
		for _, m := range x.Methods {
			for _, v := range m.Lit.Captures {
				refs[v] = true
			}
		}
	case *InterfaceLit:
		for _, parent := range x.Parents {
			walkExprRefs(parent, refs)
		}
	}
}
