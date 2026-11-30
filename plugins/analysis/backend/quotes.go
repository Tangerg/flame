package main

import (
	"math/big"
	"regexp"
	"strings"

	"github.com/Tangerg/flame/plugins/analysis/contracts/quotes"
)

var quoteDecimal = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,8})?$`)

func readQuoteDecimal(value string) (*big.Rat, bool) {
	value = strings.TrimSpace(value)
	if !quoteDecimal.MatchString(value) {
		return nil, false
	}
	return new(big.Rat).SetString(value)
}

func normalizeQuotes(input quotes.Input) quotes.Result {
	result := quotes.Result{
		Rule:  "Add tax when excluded, multiply by the supplied exchange rate, divide by the common quantity, and round half up to 2 decimal places. Compare the rounded unit prices.",
		Lines: make([]quotes.Line, len(input.Quotes)),
	}
	one := big.NewRat(1, 1)
	var lowest, highest *big.Rat
	var comparable int
	for index, offer := range input.Quotes {
		line := &result.Lines[index]
		price, priceOK := readQuoteDecimal(offer.Price)
		if !priceOK {
			line.State = quotes.InvalidPrice
			continue
		}
		rate, rateOK := readQuoteDecimal(offer.Rate)
		quantity, quantityOK := readQuoteDecimal(offer.CommonQuantity)
		if !rateOK || !quantityOK || rate.Sign() <= 0 || quantity.Sign() <= 0 ||
			strings.TrimSpace(input.Unit) == "" || (offer.Currency == input.Currency && rate.Cmp(one) != 0) {
			line.State = quotes.InvalidTerms
			continue
		}
		if !offer.TaxIncluded {
			price.Mul(price, big.NewRat(10000+offer.TaxBasisPoints, 10000))
		}
		price.Mul(price, rate).Quo(price, quantity)
		line.State = quotes.Comparable
		line.UnitPrice = price.FloatString(2)
		if lowest == nil || price.Cmp(lowest) < 0 {
			lowest = price
		}
		if highest == nil || price.Cmp(highest) > 0 {
			highest = price
		}
		comparable++
	}
	if comparable >= 2 {
		low, high := lowest.FloatString(2), highest.FloatString(2)
		roundedLow, _ := new(big.Rat).SetString(low)
		roundedHigh, _ := new(big.Rat).SetString(high)
		result.Summary = &quotes.Summary{
			Lowest: low, Highest: high, Spread: roundedHigh.Sub(roundedHigh, roundedLow).FloatString(2),
		}
	}
	return result
}
