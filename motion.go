package m2vsyntax

// maxFCode is the greatest f_code that can code motion vectors.
const maxFCode = 9

// motionVectors parses motion_vectors(direction) of a macroblock whose
// prediction is known, and updates the predictors as 7.6.3.1 and table 7-9 of
// the standard say.
func (p *parser) motionVectors(mb *Macroblock, direction int) (err error) {
	if mb.Prediction == FieldPrediction {
		for r := range 2 {
			mb.FieldSelect[r][direction] = uint8(p.read(1))
			if err = p.motionVector(mb, r, direction); err != nil {
				return
			}
		}
		return
	}
	err = p.motionVector(mb, 0, direction)
	p.predictors[1][direction] = p.predictors[0][direction]
	return
}

// motionVector parses motion_vector(r, direction).
func (p *parser) motionVector(mb *Macroblock, r int, direction int) (err error) {
	predictor := &p.predictors[r][direction]
	x, err := p.motionComponent(int(predictor.X), p.picture.FCode[direction][0])
	if err != nil {
		return
	}
	dual := mb.Prediction == DualPrime
	if dual {
		mb.DMVector[0] = p.dmVector()
	}
	// The predictors hold the vertical component in lines of the frame. A
	// field vector is predicted from half of that, rounded towards minus
	// infinity (the operator DIV of the standard).
	field := dual || mb.Prediction == FieldPrediction
	prediction := int(predictor.Y)
	if field {
		prediction >>= 1
	}
	y, err := p.motionComponent(prediction, p.picture.FCode[direction][1])
	if err != nil {
		return
	}
	if dual {
		mb.DMVector[1] = p.dmVector()
	}
	mb.Vectors[r][direction] = MotionVector{X: int16(x), Y: int16(y)}
	if field {
		y *= 2
	}
	*predictor = MotionVector{X: int16(x), Y: int16(y)}
	return
}

// motionComponent parses motion_code and motion_residual and returns the
// component of the vector they yield together with the prediction.
func (p *parser) motionComponent(prediction int, fCode uint8) (v int, err error) {
	if fCode < 1 || fCode > maxFCode {
		err = p.fail(ErrSyntax, p.pos, 0, "motion vector in a direction without a valid f_code")
		return
	}
	window := p.peek()
	e := motionLookup[window>>(64-motionWidth)]
	if e == 0 {
		err = p.invalid(motionLookup[:], motionWidth, "invalid motion_code")
		return
	}
	p.pos += e.size()
	code := e.value() - maxMotionCode
	delta := code
	if residualBits := int(fCode) - 1; code != 0 && residualBits > 0 {
		delta = (max(code, -code)-1)<<residualBits + p.read(residualBits) + 1
		if code < 0 {
			delta = -delta
		}
	}
	// The vector wraps around at the ends of the range from -limit to limit-1.
	limit := 16 << (fCode - 1)
	v = (prediction+delta+limit)&(2*limit-1) - limit
	return
}

// dmVector parses a component of dmvector (table B.11).
func (p *parser) dmVector() (v int8) {
	if !p.flag() {
		return
	}
	v = 1
	if p.flag() {
		v = -1
	}
	return
}
