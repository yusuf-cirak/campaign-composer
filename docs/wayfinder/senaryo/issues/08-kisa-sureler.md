# Uzun beklemelerin kısaltılması

Type: grilling
Status: open

## Question

1, 5, 15 dakikalık tekrarlar, 1 saatlik belirsizlik, 24 saatlik son süre, 1 ve 72 saatlik webhook bekleme süreleri bir koşuda nasıl kısalır?

- Bugün yalnızca `SCC_RETRY_WAITS` ayarlanıyor ve bütün worker'lar için ortak. Kısaltma koşuya mı, kampanyaya mı, bütün sisteme mi ait olur?
- Üretim kodunda test dalı oluşturmadan bu değer karar veren koda nasıl ulaşır? `domain` fonksiyonları süreleri bugün nereden alıyor?
- Normal kampanyanın süreleri yanlışlıkla kısalamaz. Bunu ne garanti eder?
- Kontrol işinin dakikada bir çalışması, en kısa anlamlı süreyi nasıl sınırlar?
- Her sürenin koşudaki değeri ne olur? Ekran gerçek süreyi nereden bilir?
