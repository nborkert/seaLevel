package web

// sources backs the "About our numbers" page (PRD §6.5): every default and
// data constant with where it came from and when it was last checked.
var sources = append([]Source{
	{What: "Default student loan APR", Value: "6.39% (federal Direct undergraduate, 2025-26)", URL: "https://fsapartners.ed.gov/knowledge-center/library/electronic-announcements/2025-05-30/interest-rates-direct-loans-first-disbursed-between-july-1-2025-and-june-30-2026", Verified: "Dec 2026"},
	{What: "Default credit card APR", Value: "22.83% (Federal Reserve G.19, Q3 2025)", URL: "https://www.federalreserve.gov/releases/g19/20251205/default.htm", Verified: "Dec 2026"},
	{What: "Default car loan APR", Value: "7.00% (between new 6.35% and used 11.19%)", URL: "https://experian.com/blogs/ask-experian/auto-loan-rates-financing", Verified: "Dec 2026"},
	{What: "Default salary", Value: "$60,000 (below the NACE Class of 2025 projection of about $68,680)", URL: "https://naceweb.org/job-market/compensation/class-of-2025-salary-projections-mixed", Verified: "Dec 2026"},
	{What: "Default employer match", Value: "100% up to 4% of pay", URL: "https://corporate.vanguard.com/content/dam/corp/research/pdf/how_america_saves_report_2025.pdf", Verified: "Dec 2026"},
	{What: "401(k) employee deferral limit", Value: "$24,500 (2026)", URL: "https://www.irs.gov/newsroom/401k-limit-increases-to-24500-for-2026-ira-limit-increases-to-7500", Verified: "Dec 2026"},
	{What: "IRA contribution limit", Value: "$7,500 (2026)", URL: "https://www.irs.gov/newsroom/401k-limit-increases-to-24500-for-2026-ira-limit-increases-to-7500", Verified: "Dec 2026"},
	{What: "Emergency fund target", Value: "3 months of essentials (common guidance: 3 to 6)", URL: "https://www.experian.com/blogs/ask-experian/do-you-really-need-to-save-three-to-six-months-worth-of-expenses", Verified: "Dec 2026"},
	{What: "Rent reference line", Value: "30% of take-home pay", URL: "https://www.jchs.harvard.edu/press-releases/new-report-highlights-unease-housing-market-amid-worsening-affordability-crisis", Verified: "Dec 2026"},
	{What: "RAP payment tiers", Value: "1% to 10% of AGI by $10k tier, minus $50 per dependent, $10 minimum", URL: "https://www.everycrsreport.com/files/2025-07-31_IF13075_d08bd35bed70265ba5facbc55c4135b864a1f534.html", Verified: "Dec 2026"},
	{What: "Expected return and inflation", Value: "7% nominal yearly return, 3% inflation (assumptions, not predictions)", URL: "https://www.investor.gov/financial-tools-calculators/calculators/compound-interest-calculator", Verified: "Dec 2026"},
}, babySources()...)
