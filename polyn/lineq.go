package polyn

import (
	"errors"
	"fmt"
	"sort"

	"github.com/npillmayer/arithm"
)

var (
	// ErrEmptyEquationList indicates no equations were supplied to AddEqs.
	ErrEmptyEquationList = errors.New("empty list of equations")
	// ErrInconsistentEquation indicates an equation reduced to 0 = c with c != 0.
	ErrInconsistentEquation = errors.New("inconsistent equation")
	// ErrNilSolver indicates that an operation requires a non-nil solver.
	ErrNilSolver = errors.New("polyn: nil solver")
	// ErrInvalidSolver indicates a solver not initialized by NewLinEqSolver.
	ErrInvalidSolver = errors.New("polyn: uninitialized solver")
	// ErrInvalidVariableCount indicates a nonpositive reservation size.
	ErrInvalidVariableCount = errors.New("polyn: variable count must be positive")
	// ErrVariableIDsExhausted indicates insufficient remaining positive int IDs.
	ErrVariableIDsExhausted = errors.New("polyn: insufficient variable IDs")
)

/*
----------------------------------------------------------------------

Objects and interfaces for solving systems of linear equations (LEQ).

Inspired by Donald E. Knuth's MetaFont, John Hobby's MetaPost and by
a Lua project by John D. Ramsdell: http://luaforge.net/projects/lineqpp/
*/

// VariableResolver optionally supplies diagnostic names, receives solved values,
// and marks disposable variables. A solver works without a resolver.
// Methods run synchronously during solver operations; they must not reenter or
// mutate the same solver.
type VariableResolver interface {
	// GetVariableName returns a display name for a positive variable ID.
	GetVariableName(int) string
	// SetVariableSolved is called when a variable becomes numerically known.
	SetVariableSolved(int, float64)
	// IsCapsule reports whether a variable is out of scope and may be discarded.
	// Return false for variables whose results or relationships are still needed.
	IsCapsule(int) bool
}

// EquationMap maps a dependent variable ID to its right-hand-side expression.
type EquationMap map[int]Polynomial

// SolvedMap maps a solved variable ID to a constant polynomial.
type SolvedMap map[int]Polynomial

// === System of linear equations =======================================

// LinEqSolver incrementally solves a system of linear equalities. AddEq and
// AddEqs propagate each new equation immediately; unresolved variables remain
// symbolic until enough independent equations arrive. Value reports numeric
// results without assigning arbitrary values to free variables.
//
// Construct a solver with NewLinEqSolver. Its zero value is not ready for use.
// Each instance owns its variable IDs and state. Do not copy a solver by
// assignment; use Clone for an independent copy. Operations on a mutable solver,
// including queries, require sequential access. Concurrent Clone calls and
// rebinding into independent trials, and Expr.Evaluate/Value calls may read an
// unchanged source; none may overlap mutations of that source. Independent
// solvers may run concurrently.
// There is no public operation to remove equations or reset the system.
type LinEqSolver struct {
	dependents        EquationMap      // dependent variable at position i has dependencies[i]
	solved            SolvedMap        // map x.i => numeric
	varresolver       VariableResolver // to resolve variable names from term positions
	showdependencies  bool             // continuously show dependent variables
	highestVariableID int              // greatest positive ID reserved or observed before simplification
	identity          *solverIdentity  // immutable, unique to this instance
	cloneSource       *solverIdentity  // immediate source identity, without retaining its solver
	cloneLimit        int              // source high-water mark at cloning time
}

// NewLinEqSolver creates a new system of linear equations.
func NewLinEqSolver() *LinEqSolver {
	leq := LinEqSolver{
		dependents:       make(EquationMap),
		solved:           make(SolvedMap),
		showdependencies: false,
		identity:         new(solverIdentity),
	}
	return &leq
}

// NextVariableID returns the first ID above all positive IDs reserved or submitted
// to this solver, or zero if the int range is exhausted. It does not reserve the ID.
// IDs are never reused, including after failed submissions or capsule cleanup.
// Index selection and equation insertion require sequential access to a solver.
func (leq *LinEqSolver) NextVariableID() int {
	if leq.highestVariableID == int(^uint(0)>>1) {
		return 0
	}
	return leq.highestVariableID + 1
}

func (leq *LinEqSolver) validate() error {
	if leq == nil {
		return ErrNilSolver
	}
	if leq.dependents == nil || leq.solved == nil || leq.identity == nil {
		return ErrInvalidSolver
	}
	return nil
}

// ReserveVariables reserves n consecutive positive IDs and returns the first.
// It advances the same high-water mark used by AddEq and NextVariableID, without
// adding equations, solving variables, notifying a resolver, or harvesting
// capsules. A successful reservation is never reclaimed. A nonpositive count,
// invalid solver, or exhausted range returns zero and an error without changing
// the mark. Access to the solver must be sequential.
func (leq *LinEqSolver) ReserveVariables(n int) (int, error) {
	if err := leq.validate(); err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, ErrInvalidVariableCount
	}
	if n > int(^uint(0)>>1)-leq.highestVariableID {
		return 0, ErrVariableIDsExhausted
	}
	first := leq.highestVariableID + 1
	leq.highestVariableID += n
	return first, nil
}

// Value looks up a numerically solved variable. The boolean distinguishes an
// unknown variable from a solved zero. ID zero is the constant term, not a
// variable; nonpositive and unknown IDs return (0, false).
func (leq *LinEqSolver) Value(id int) (float64, bool) {
	if id <= 0 {
		return 0, false
	}
	p, ok := leq.solved[id]
	if !ok {
		return 0, false
	}
	return p.GetConstantValue(), true
}

// Observe raw keys before normalization or substitution can remove them.
func (leq *LinEqSolver) observeVariableIDs(p Polynomial) {
	for id := range p.terms {
		if id > leq.highestVariableID {
			leq.highestVariableID = id
		}
	}
}

// Adapter helper to keep deterministic ascending iteration over equation maps.
// Keys are snapshotted so callbacks may remove entries from m safely.
func forEachEquationAscending(m map[int]Polynomial, fn func(int, Polynomial) error) error {
	if m == nil {
		return nil
	}
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, i := range keys {
		v, ok := m[i]
		if !ok { // key may have been removed by callback
			continue
		}
		if err := fn(i, v); err != nil {
			return err
		}
	}
	return nil
}

func equationMapSize(m map[int]Polynomial) int {
	if m == nil {
		return 0
	}
	return len(m)
}

// SetVariableResolver installs an optional resolver for names, notifications,
// and capsule cleanup. Passing nil disables these hooks. Already solved values
// are not replayed; use Value to query them or install the resolver before
// submitting equations.
func (leq *LinEqSolver) SetVariableResolver(resolver VariableResolver) {
	leq.varresolver = resolver
}

// Collect all currently solved variables from a system of linear equations.
// Solved variables are returned as a map: i(var) -> numeric, where i(var) is an
// integer representing the position of variable var.
func (leq *LinEqSolver) getSolvedVars() map[int]float64 {
	setOfSolved := make(map[int]float64)
	if equationMapSize(leq.solved) == 0 {
		return setOfSolved
	}
	_ = forEachEquationAscending(leq.solved, func(i int, p Polynomial) error {
		setOfSolved[i] = p.GetCoeffForTerm(0) // for every x.i = p[x.i = c]
		return nil
	})
	return setOfSolved
}

// AddEq adds the equation 0 = p and immediately propagates its consequences.
// It returns the same solver and, for a contradiction, an error wrapping
// ErrInconsistentEquation. An underdetermined system is not an error.
//
// Submission may mutate p's coefficient map; use CopyPolynomial if p is needed
// afterward. Variable IDs are observed before simplification, including IDs
// with zero coefficients and IDs in rejected equations. No rollback is promised
// on failure. If a resolver is installed, eligible capsules are cleaned up
// after a successful submission.
func (leq *LinEqSolver) AddEq(p Polynomial) (*LinEqSolver, error) {
	leq.observeVariableIDs(p)
	var err error
	leq, err = leq.addEq(p, false)
	if leq.showdependencies {
		leq.Dump(leq.varresolver)
	}
	return leq, err
}

// AddEqs adds a set of linear equations to the LEQ system.
// See AddEq. All supplied variable IDs are observed before processing, even if
// an equation fails. The batch is not transactional: earlier equations may
// already have taken effect when an error is returned.
// An empty slice returns ErrEmptyEquationList. Input polynomials may be mutated,
// as with AddEq. Capsule cleanup is deferred until the final equation succeeds.
func (leq *LinEqSolver) AddEqs(plist []Polynomial) (*LinEqSolver, error) {
	for _, p := range plist {
		leq.observeVariableIDs(p)
	}
	l := len(plist)
	if l == 0 {
		T().Errorf("given empty list of equations")
		return leq, ErrEmptyEquationList
	} else {
		for i, p := range plist {
			T().Debugf("adding equation %d/%d: 0 = %s", i+1, l, p)
			var err error
			leq, err = leq.addEq(p, i+1 < l)
			if err != nil {
				return leq, err
			}
		}
	}
	if leq.showdependencies {
		leq.Dump(leq.varresolver)
	}
	return leq, nil
}

// If parameter cont is true, expect another equation immediately after this
// one. This is necessary to suppress harvesting of capsules.
func (leq *LinEqSolver) addEq(p Polynomial, cont bool) (*LinEqSolver, error) {
	p = p.Zap()
	T().P("op", "new equation").Infof("0 = %s", leq.PolynString(p))
	// substitute solved in new equation
	p = leq.substituteSolved(0, p, leq.solved)
	if coeff, off := p.isOff(); !off { //  :-))  no pun intended
		// select x.i=p(i)
		i, _ := p.maxCoeff(leq.dependents) // start with max (free) coefficient of p
		var err error
		p, err = leq.activateEquationTowards(i, p) // now  x.i = -1/a * p(...).
		if err != nil {
			return leq, err
		}
		// Phase 1: substitute P(i) in every x.j=P(j)
		D, err := leq.updateDependentVariables(i, p)
		if err != nil {
			return leq, err
		}
		// done, now split solved x from D' off to S'
		S := make(SolvedMap)                                                    // set up S' of solved
		if err := forEachEquationAscending(D, func(i int, p Polynomial) error { // for every x.i=p(i) in D'
			if ok, rhs := solved(p); ok {
				S[i] = rhs   // add x.i to S'
				delete(D, i) // remove x.i from D'
			}
			return nil
		}); err != nil {
			return leq, err
		}
		// substitute solved: subst s in S' into d in D'
		//T.Info("---------- subst solved -----------")
		if err := forEachEquationAscending(D, func(i int, p Polynomial) error { // for every x.i=p(i) in D'
			p = leq.substituteSolved(i, p, S)
			if ok, rhs := solved(p); ok {
				S[i] = rhs   // add x.i to S'
				delete(D, i) // remove x.i from D'
			}
			return nil
		}); err != nil {
			return leq, err
		}
		//T.Info("-----------------------------------")
		// done, update sets S and D
		_ = forEachEquationAscending(S, func(i int, p Polynomial) error { // S = S + S'
			leq.setSolved(i, p)
			return nil
		})
		leq.dependents = D // D = D'
	} else if !arithm.Is0(coeff) {
		return leq, fmt.Errorf("%w: 0 = %s (off by %g)", ErrInconsistentEquation, leq.PolynString(p), coeff)
	}
	if !cont { // if this equation is not part of an equation-pair
		leq.harvestCapsules()
	}
	return leq, nil
}

// Reduce the incoming equation against the existing dependent variables, then
// substitute its pivot back into every dependency. The invariant is that each
// dependent RHS contains only free variables. This prevents losing an existing
// equation when the new equation initially isolates the same dependent variable.
func (leq *LinEqSolver) updateDependentVariables(i int, p Polynomial) (EquationMap, error) {
	// Recover 0 = p - x.i from the initially activated equation. Preserve i as
	// the preferred pivot if it remains free after eliminating dependents.
	row := p.CopyPolynomial().SetTerm(i, -1)
	D := make(EquationMap, len(leq.dependents)+1)
	_ = forEachEquationAscending(leq.dependents, func(j int, q Polynomial) error {
		row = row.substitute(j, q)
		D[j] = q.CopyPolynomial()
		return nil
	})
	row = row.Zap()
	if coeff, off := row.isOff(); off {
		if !arithm.Is0(coeff) {
			return nil, fmt.Errorf("%w: 0 = %s (off by %g)", ErrInconsistentEquation, leq.PolynString(row), coeff)
		}
		return D, nil // redundant equality; retain all existing dependencies
	}
	if !termContains(row, i) {
		i, _ = row.maxCoeff(nil)
	}
	pivot, err := leq.activateEquationTowards(i, row)
	if err != nil {
		return nil, err
	}
	_ = forEachEquationAscending(D, func(j int, q Polynomial) error {
		D[j] = q.substitute(i, pivot)
		return nil
	})
	D[i] = pivot
	return D, nil
}

// Check if a polynomial is constant, i.e. solves an equation.
func solved(p Polynomial) (bool, Polynomial) {
	if rhs, isconst := p.IsConstant(); isconst {
		rhs = arithm.Round(rhs) // round to epsilon
		p = p.SetTerm(0, rhs)   // replace const coeff by rounded value
		return true, p
	}
	return false, p
}

// Does this polynomial contain x.i ?
func termContains(p Polynomial, i int) bool {
	return !arithm.Is0(p.GetCoeffForTerm(i))
}

// Substitute term x.i=p(i) for x.i in q(j). p(i) may contain a.j*x.j,
// resulting in an equation x.j=q(j) with x.j in q(j). We then resolve
// for x.j. This may result in the elimination of x.j. We then return 0=q'.
//
// Returns the resulting - possibly new - equation.
func subst(i int, p Polynomial, j int, q Polynomial) (int, Polynomial, error) {
	ai := q.GetCoeffForTerm(i) // a.i in q
	if !arithm.Is0(ai) {       // if variable x.i exists in q
		delete(q.terms, i) // remove a.i*x.i in q (to be replaced)
		var err error
		p, err = p.Multiply(NewConstantPolynomial(ai), true) // scale p(i) by a.i of q
		if err != nil {
			return 0, Polynomial{}, err
		}
		q = q.Add(p, false).Zap()  // now insert p(i) into q(j)
		aj := q.GetCoeffForTerm(j) // results in a.j*x.j in q(j) ?
		if arithm.Is0(aj) {        // no => we're done
			// do nothing
		} else if arithm.Is1(aj) { // x.j = c + x.j + ...  => eliminate x.j and activate for free x.k
			delete(q.terms, j) // remove x.j from RHS q
			j = 0              // set LHS to 'impossible' variable x.0
		} else { // x.j = c + a.j*x.j + ...  => scale RHS by -1(a.j-1)
			a := -1.0 / (aj - 1.0)        // a = -1/(a.j-1)
			c := NewConstantPolynomial(a) //
			delete(q.terms, j)            // now remove a.j*x.j from RHS q
			q, err = q.Multiply(c, false) // and multiply RHS by -1/(a.j-1)
			if err != nil {
				return 0, Polynomial{}, err
			}
			q = q.Zap()
		}
	}
	return j, q, nil // return x.j = q'(j)

}

// Helper: number of variables in RHS of an equation.
func termlength(p Polynomial) int {
	return p.TermCount()
}

// In an equation, substitute all variables which are already known.
func (leq *LinEqSolver) substituteSolved(j int, p Polynomial, solved map[int]Polynomial) Polynomial {
	T().Debugf("---------- subst solved -----------")
	_ = forEachEquationAscending(solved, func(i int, rhs Polynomial) error { // iterate over all solved x.i = c
		c := rhs.GetConstantValue()
		coeff := p.GetCoeffForTerm(i)
		if !arithm.Is0(coeff) {
			coeff = coeff * c
			pc := p.GetConstantValue()
			p.SetTerm(0, pc+coeff)
			delete(p.terms, i)
			T().P("op", "subst-solved").Debugf("%s = %g  =>  RHS = %s",
				leq.VarString(i), c, leq.PolynString(p))
			if j > 0 {
				varname := leq.VarString(j)
				T().P("var", varname).Infof("## %s = %s", varname, leq.PolynString(p))
			} else {
				T().P("op", "subst known").Infof("# 0 = %s", leq.PolynString(p))
			}
		}
		return nil
	})
	T().Debugf("-----------------------------------")
	return p
}

// Transform an equation 0 = p(a x.i) to make x.i the dependent variable, i.e.
// x.i = -1/a * p(...).
func (leq *LinEqSolver) activateEquationTowards(i int, p Polynomial) (Polynomial, error) {
	coeff := p.GetCoeffForTerm(i)
	if arithm.Is0(coeff) {
		return Polynomial{}, fmt.Errorf("cannot activate equation towards %s: zero coefficient", leq.VarString(i))
	}
	delete(p.terms, i) // remove term x.i from RHS(p)
	pp := NewConstantPolynomial(-1.0 / coeff)
	var err error
	p, err = p.Multiply(pp, true)
	if err != nil {
		return Polynomial{}, err
	}
	p = p.Zap()
	//T.P("op", "activate").Infof("## %s = %s", leq.VarString(i), leq.PolynString(p))
	varname := leq.VarString(i)
	T().P("var", varname).Infof("## %s = %s", varname, leq.PolynString(p))
	return p, nil
}

// Mark a variable as solved. Sends a message to the variable resolver.
func (leq *LinEqSolver) setSolved(i int, p Polynomial) {
	c := p.GetConstantValue()
	varname := leq.VarString(i)
	T().P("var", varname).Infof("#### %s = %g", varname, c)
	leq.solved[i] = p // move x.i to set of solved variables
	if leq.varresolver != nil {
		leq.varresolver.SetVariableSolved(i, c) // notify variable solver
	}
}

// VarString returns a readable variable name for an internal variable.
// Uses a VariableResolver, if present.
func (leq *LinEqSolver) VarString(i int) string {
	if leq.varresolver == nil {
		return fmt.Sprintf("x.%d", i)
	}
	return leq.varresolver.GetVariableName(i)
}

// PolynString outputs a polynomial as string. Uses VariableResolver, if present.
func (leq *LinEqSolver) PolynString(p Polynomial) string {
	if leq.varresolver != nil {
		return p.TraceString(leq.varresolver)
	}
	return p.String()
}

// === Capsules ==============================================================

/* 'Capsule' is a MetaFont terminus for variables in the LEQ, which have
 * fallen out of scope. This may happen on "endgroup", if a variable has
 * been "save"d, or with assignments, where the old incarnation of an
 * lvalue may still be entangled in the LEQ. Capsules may still be relevant
 * in the LEQ, but are of no further interest to the user.
 *
 * The typical case in MetaFont ist the use of "whatever", e.g. in the
 * equation z0 = whatever[z1,z2] (z0 is somewhere on the straight line
 * trough z1 and z2). "whatever" is defined as "begingroup save ?; ? endgroup".
 * The variable ? falls out of scope, but is still relevant for solving the
 * equations for z0 (the above command produces 2 equations).
 */

// Remove all equations which are dependent on a capsule, but only if the
// capsule is a loner. If a capsule occurs in at least 2 equations, it
// is still relevant for solving the LEQ.
func (leq *LinEqSolver) harvestCapsules() {
	var counts = make(map[int]int)
	_ = forEachEquationAscending(leq.dependents, func(w int, pw Polynomial) error { // iterate over all dependent x.w = p.w
		leq.checkAndCountCapsule(w, counts) // check LHS variable
		for _, i := range pw.Exponents() {  // get every term.i
			if i > 0 { // omit constant term
				leq.checkAndCountCapsule(i, counts)
			}
		}
		return nil
	})
	_ = forEachEquationAscending(leq.solved, func(j int, _ Polynomial) error { // count solved capsules
		leq.checkAndCountCapsule(j, counts)
		return nil
	})
	for pos, count := range counts { // now remove capsules with count == 1
		if count == 1 { // only remove loners
			T().P("capsule", pos).Debugf("capsule removed")
			leq.retractVariable(pos)
		}
	}
}

// Helper for counting capsule references. Updates the count for a capsule.
func (leq *LinEqSolver) checkAndCountCapsule(i int, counts map[int]int) {
	if leq.varresolver != nil && leq.varresolver.IsCapsule(i) {
		counts[i]++
		//T.P("capsule", i).Debugf("capsule counted, #=%d", counts[i])
	}
}

/* If a capsule is removed, all equations containing the capsule must
 * be deleted from the LEQ.
 *
 * TODO: The whole procedure for removing capsules is awfully inefficient:
 * lots of set iterations (some nested loops) and set creations. But for
 * my use cases the number of simultaneous equations is small, therefore
 * I'll clean this up sometime later... :-)
 */
func (leq *LinEqSolver) retractVariable(i int) {
	if _, ok := leq.solved[i]; ok {
		T().Debugf("unsolve %s", leq.VarString(i))
		delete(leq.solved, i)
	}
	delete(leq.dependents, i)                                                      // possibly remove from dependents
	eqs := make(EquationMap)                                                       // set of equation indices, i.e. int
	_ = forEachEquationAscending(leq.dependents, func(j int, p Polynomial) error { // iterate over dependents
		if a := p.GetCoeffForTerm(i); !arithm.Is0(a) { // yes, x.i in p
			eqs[j] = p // mark for deletion, as it is invalid now
		}
		return nil
	})
	_ = forEachEquationAscending(eqs, func(j int, _ Polynomial) error { // iterate over marked equations
		delete(leq.dependents, j)
		return nil
	})
}

// === Utilities =============================================================

// Dump writes the current dependent and solved equations to standard output.
// It uses resolv for display names, or generic x.<ID> names if resolv is nil.
func (leq *LinEqSolver) Dump(resolv VariableResolver) {
	fmt.Println("----------------------------------------------------------------------")
	fmt.Println("Dependents:                                                        LEQ")
	_ = forEachEquationAscending(leq.dependents, func(k int, p Polynomial) error { // for every x.i = p[x.i]
		fmt.Printf("\t%s = %s\n", TraceStringVar(k, resolv), p.TraceString(resolv))
		return nil
	})
	fmt.Println("Solved:")
	_ = forEachEquationAscending(leq.solved, func(k int, p Polynomial) error { // for every x.i = { c }
		fmt.Printf("\t%s = %g\n", TraceStringVar(k, resolv), p.GetConstantValue())
		return nil
	})
	fmt.Println("----------------------------------------------------------------------")
}
