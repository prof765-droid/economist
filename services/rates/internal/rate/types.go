package rate

// KeyRate — ключевая ставка, действующая с Date. ЦБ публикует её только
// за рабочие дни: ставка на выходной — последняя запись не позже него.
type KeyRate struct {
	Date  Date
	Value Rate
}
