package rate

// KeyRate — ключевая ставка, действующая с Date. ЦБ публикует её только
// за рабочие дни: ставка на выходной — последняя запись не позже него.
type KeyRate struct {
	Date  Date
	Value Rate
}

// DepositRate — средняя максимальная ставка по вкладам за период
// [PeriodStart, PeriodEnd): конец не включается, поэтому соседние декады
// стыкуются без зазора и наложения (дизайн 9.2).
type DepositRate struct {
	PeriodStart Date
	PeriodEnd   Date
	Value       Rate
}
