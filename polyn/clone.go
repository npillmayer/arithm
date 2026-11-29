package polyn

import "maps"

// A nonzero-sized allocation gives each solver a distinct comparable identity.
// Clones retain this token, never the source solver or an ancestry chain.
type solverIdentity struct{ marker byte }

// Clone returns an independent copy of s, preserving its equations, solved
// values, variable IDs, and allocation high-water mark. Unresolved variables
// remain unresolved. It neither submits equations nor invokes resolver methods
// or capsule cleanup. The clone has no VariableResolver; installing one later
// does not replay already solved values. Use Expr.Rebind or Point.Rebind to
// obtain corresponding handles in the clone.
//
// Clone copies the current state, including any changes made before a failed
// submission; it does not provide rollback. It returns nil with ErrNilSolver
// or ErrInvalidSolver for a nil or uninitialized receiver.
//
// Multiple Clone calls may concurrently read an unchanged source. Clone does
// not freeze s or synchronize writers: no source mutation may overlap cloning.
// Each resulting solver requires sequential use, but independent clones may
// run concurrently.
func (s *LinEqSolver) Clone() (*LinEqSolver, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	return &LinEqSolver{
		dependents:        cloneEquations(s.dependents),
		solved:            cloneEquations(s.solved),
		showdependencies:  s.showdependencies,
		highestVariableID: s.highestVariableID,
		identity:          new(solverIdentity),
		cloneSource:       s.identity,
		cloneLimit:        s.highestVariableID,
	}, nil
}

func cloneEquations(eqs map[int]Polynomial) map[int]Polynomial {
	copy := make(map[int]Polynomial, len(eqs))
	for id, p := range eqs {
		// Copy the exact coefficients without normalization or evaluation.
		copy[id] = Polynomial{terms: maps.Clone(p.terms)}
	}
	return copy
}
