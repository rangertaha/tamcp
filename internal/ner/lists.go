package ner

import "strings"

func set(s string) map[string]bool {
	out := map[string]bool{}
	for _, l := range strings.Split(s, ",") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			out[l] = true
		}
	}
	return out
}

// Names are matched as they are written here, the longest one first.
var organizations = set(`
	3M, AbbVie, Abbott, Adobe, Airbnb, Airbus, Alibaba, Alphabet, Amazon, AMD, American Airlines,
	American Express, Amgen, Anthropic, Apple, Applied Materials, ASML, AstraZeneca, AT&T, Baidu,
	Bank of America, Bank of England, Bank of Japan, Barclays, Bayer, Berkshire Hathaway, Binance,
	BlackRock, Blackstone, Bloomberg, BMW, BNP Paribas, Boeing, BP, Bristol Myers Squibb, Broadcom,
	Capital One, Cargill, Caterpillar, CFTC, Charles Schwab, Chevron, Cisco, Citadel, Citi, Citigroup,
	Coca-Cola, Coinbase, Comcast, ConocoPhillips, Costco, Credit Suisse, CVS, Dell, Delta Air Lines,
	Deutsche Bank, Disney, DoorDash, eBay, Eli Lilly, European Central Bank, European Commission,
	European Union, Exxon, ExxonMobil, Exxon Mobil, FAA, Facebook, FBI, FDA, FDIC, Federal Reserve,
	Federal Trade Commission, FedEx, Ford, Foxconn, FTC, General Electric, General Motors, Gilead,
	GlaxoSmithKline, Goldman Sachs, Google, Home Depot, Honda, Honeywell, HP, HSBC, Huawei, IBM, IMF,
	Instagram, Intel, International Monetary Fund, Johnson & Johnson, Johnson and Johnson, JPMorgan,
	JPMorgan Chase, JP Morgan, Kraft Heinz, Lehman Brothers, LinkedIn, Lockheed Martin, Lyft, Mastercard,
	McDonald's, Merck, Meta Platforms, Micron, Microsoft, Moderna, Moody's, Morgan Stanley, NASA, Nasdaq,
	NATO, Nestle, Netflix, New York Stock Exchange, New York Times, Nike, Nintendo, Nokia, Northrop Grumman,
	Novartis, Novo Nordisk, Nvidia, NVIDIA, NYSE, OPEC, OpenAI, Oracle, Palantir, PayPal, PepsiCo, Pfizer,
	Pinterest, Procter & Gamble, Qualcomm, Raytheon, Reuters, Robinhood, Roche, Salesforce, Samsung, SEC,
	Securities and Exchange Commission, Siemens, Silicon Valley Bank, Snowflake, SoftBank, Sony, SpaceX,
	Spotify, Standard & Poor's, Starbucks, Taiwan Semiconductor, Tencent, Tesla, Texas Instruments,
	Toyota, TSMC, Twitter, Uber, UBS, UNICEF, UnitedHealth, United Airlines, United Nations, Verizon,
	Volkswagen, Wall Street Journal, Walmart, Warner Bros, Wells Fargo, WHO, World Bank,
	World Health Organization, World Trade Organization, WTO, YouTube
`)

// Companies whose name is also a common word. They count inside a sentence,
// not as its first word.
var ambiguous = set(`Block, Chase, Gap, Meta, Shell, Snap, Square, Target, Visa, Zoom, Treasury, Congress`)

var locations = set(`
	Afghanistan, Africa, Alabama, Alaska, Algeria, Amsterdam, Angola, Antarctica, Argentina, Arizona,
	Arkansas, Asia, Athens, Atlanta, Austin, Australia, Austria, Azerbaijan, Bahrain, Baltimore, Bangkok,
	Bangladesh, Barcelona, Beijing, Belarus, Belgium, Berlin, Bolivia, Boston, Brazil, Britain, Brooklyn,
	Brussels, Budapest, Buenos Aires, Bulgaria, Cairo, California, Cambodia, Canada, Cape Town, Chicago,
	Chile, China, Colombia, Colorado, Connecticut, Copenhagen, Costa Rica, Croatia, Cuba, Cupertino, Cyprus,
	Czech Republic, Dallas, Delaware, Delhi, Denmark, Denver, Detroit, Dubai, Dublin, Ecuador, Egypt,
	El Salvador, England, Estonia, Ethiopia, Europe, Finland, Florida, France, Frankfurt, Geneva, Germany,
	Ghana, Greece, Greenland, Guatemala, Hawaii, Helsinki, Hong Kong, Houston, Hungary, Iceland, Idaho,
	Illinois, India, Indiana, Indonesia, Iowa, Iran, Iraq, Ireland, Israel, Istanbul, Italy, Jakarta, Japan,
	Jerusalem, Johannesburg, Kansas, Kazakhstan, Kentucky, Kenya, Kuwait, Kyiv, Las Vegas, Latin America,
	Latvia, Lebanon, Libya, Lisbon, Lithuania, London, Los Angeles, Louisiana, Luxembourg, Madrid, Maine,
	Malaysia, Manhattan, Manila, Maryland, Massachusetts, Melbourne, Mexico, Mexico City, Miami, Michigan,
	Middle East, Milan, Minnesota, Mississippi, Missouri, Montana, Montreal, Morocco, Moscow, Mumbai, Munich,
	Nebraska, Netherlands, Nevada, New Delhi, New Hampshire, New Jersey, New Mexico, New York, New York City,
	New Zealand, Nigeria, North America, North Carolina, North Dakota, North Korea, Norway, Ohio, Oklahoma,
	Oregon, Oslo, Pakistan, Palo Alto, Panama, Paris, Pennsylvania, Peru, Philadelphia, Philippines, Phoenix,
	Poland, Portugal, Prague, Qatar, Redmond, Rhode Island, Riyadh, Romania, Rome, Russia, San Diego,
	San Francisco, San Jose, Sao Paulo, Saudi Arabia, Scotland, Seattle, Seoul, Serbia, Shanghai, Shenzhen,
	Silicon Valley, Singapore, Slovakia, Slovenia, South Africa, South America, South Carolina, South Dakota,
	South Korea, Spain, Sri Lanka, Stockholm, Sweden, Switzerland, Sydney, Syria, Taipei, Taiwan, Tehran,
	Tel Aviv, Tennessee, Texas, Thailand, Tokyo, Toronto, Tunisia, Turkey, U.K., U.S., U.S.A., UAE, UK,
	Ukraine, United Arab Emirates, United Kingdom, United States, United States of America, Uruguay, USA, Utah,
	Vancouver, Venezuela, Vermont, Vienna, Vietnam, Virginia, Warsaw, Washington, Washington D.C., West Virginia,
	Wisconsin, Wyoming, Yemen, Zurich
`)

// A name that starts with one of these is a person.
var firstNames = set(`
	Aaron, Abigail, Adam, Ahmed, Alan, Albert, Alejandro, Alex, Alexander, Alexandra, Ali, Alice, Amanda, Amy,
	Ana, Andrea, Andrew, Andy, Angela, Anna, Anne, Anthony, Antonio, Arthur, Ashley, Barbara, Barack, Ben,
	Benjamin, Bernard, Beth, Bill, Bob, Brad, Brandon, Brian, Bruce, Carl, Carlos, Carol, Caroline, Catherine,
	Charles, Charlie, Chris, Christian, Christina, Christine, Christopher, Cynthia, Daniel, David, Deborah,
	Dennis, Diana, Diane, Donald, Donna, Dorothy, Doug, Douglas, Edward, Elena, Elizabeth, Ellen, Elon, Emily,
	Emma, Emmanuel, Eric, Eva, Evan, Fatima, Francis, Francisco, Frank, Fred, Gary, George, Gerald, Gina, Grace,
	Greg, Gregory, Hannah, Harold, Harry, Heather, Helen, Henry, Howard, Hugh, Ian, Jack, Jacob, James, Jamie,
	Jane, Janet, Jason, Jean, Jeff, Jeffrey, Jennifer, Jensen, Jeremy, Jerome, Jerry, Jessica, Jim, Joan, Joe,
	Johan, John, Jon, Jonathan, Jose, Joseph, Joshua, Juan, Judith, Julia, Julie, Justin, Karen, Katherine,
	Kathleen, Keith, Kelly, Ken, Kenneth, Kevin, Kim, Kimberly, Larry, Laura, Lauren, Lawrence, Lee, Leo, Linda,
	Lisa, Louis, Lucas, Luis, Luke, Marc, Marco, Margaret, Maria, Marie, Marissa, Mark, Martha, Martin, Mary,
	Matt, Matthew, Megan, Melissa, Michael, Michelle, Miguel, Mike, Mohamed, Mohammed, Nancy, Natalie, Nathan,
	Neil, Nicholas, Nicole, Nick, Noah, Oliver, Olivia, Oscar, Pamela, Patricia, Patrick, Paul, Pedro, Peter,
	Philip, Priya, Rachel, Ralph, Raymond, Rebecca, Richard, Rick, Rob, Robert, Roger, Ronald, Rose, Roy, Russell,
	Ruth, Ryan, Sam, Samantha, Samuel, Sandra, Sara, Sarah, Satya, Scott, Sean, Sergey, Sharon, Sheryl, Simon,
	Sofia, Sophia, Stephanie, Stephen, Steve, Steven, Sundar, Susan, Teresa, Thomas, Tim, Timothy, Todd, Tom,
	Tony, Tyler, Victor, Victoria, Vincent, Vladimir, Walter, Warren, Wayne, Wei, William, Xi, Zachary
`)

// The capitalized words after one of these are a person.
var titles = set(`
	Mr, Mrs, Ms, Miss, Dr, Prof, Professor, Sir, Judge, Justice, Senator, Sen, Representative, Rep, Congressman,
	Congresswoman, Governor, Gov, Mayor, President, Vice President, Prime Minister, Chancellor, Minister,
	Secretary, Chairman, Chairwoman, Chair, CEO, CFO, COO, CTO, Chief Executive, Chief Executive Officer,
	Chief Financial Officer, Chief Operating Officer, Chief Economist, Director, Analyst, General, Captain, King,
	Queen, Prince, Princess, Pope, Founder, Co-founder,
	chief executive, chief executive officer, chief financial officer, chief operating officer, chief economist,
	president, chairman, chairwoman, chair, senator, governor, mayor, minister, prime minister, analyst, founder,
	co-founder, judge, director, economist, spokesman, spokeswoman, spokesperson
`)

// A name that ends with one of these is an organization.
var orgSuffixes = set(`
	Inc, Incorporated, Corp, Corporation, Co, Company, Ltd, Limited, LLC, LLP, LP, PLC, plc, AG, SA, NV, SE, GmbH,
	Group, Holdings, Partners, Capital, Securities, Technologies, Technology, Systems, Industries, Pharmaceuticals,
	Therapeutics, Biosciences, Motors, Airlines, Airways, Bancorp, Bank, Financial, Investments, Ventures,
	Foundation, Institute, University, College, Association, Agency, Commission, Committee, Ministry, Department,
	Authority, Exchange, Union, Council, Laboratories, Labs, Software, Semiconductor, Entertainment, Media,
	Insurance, Energy, Petroleum, Resources, Trust, Fund, Court, Parliament, Senate
`)

// These can be followed by "of" and more of the name, like Department of
// Justice.
var orgOf = set(`Bank, University, College, Department, Ministry, Institute, Board, Bureau, Office, House, Court,
	Council, Federation, Association, Academy, Chamber`)

// Capitalized words that aren't names.
var notNames = set(`
	A, An, The, This, That, These, Those, I, He, She, It, We, You, They, His, Her, Its, Our, Your, Their, My, In, On,
	At, By, For, From, To, Of, With, As, If, When, While, After, Before, Since, Until, But, And, Or, So, Yet, Not, No,
	Yes, There, Here, What, Who, Why, How, Where, Which, Is, Are, Was, Were, Be, Has, Have, Had, Do, Does, Did, Will,
	Would, Can, Could, Should, May, Might, Must, All, Some, Many, Most, More, Both, Each, Every, Any, New, Old, Last,
	Next, First, Second, Third, Also, However, Meanwhile, Although, Because, Despite, During, Over, Under, Earlier,
	Later, Now, Then, Today, Yesterday, Tomorrow, Shares, Stocks, Stock, Analysts, Investors, Revenue, Sales, Profit,
	Earnings, Monday, Tuesday, Wednesday, Thursday, Friday, Saturday, Sunday, January, February, March, April, June,
	July, August, September, October, November, December, According, About, Between, Among, Following, Former
`)
