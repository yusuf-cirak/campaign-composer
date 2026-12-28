# "Hepsini çalıştır"ın kapsamı ve süresi

Type: grilling
Status: resolved
Blocked by: 08

## Question

"Hepsini çalıştır" hangi senaryoları, hangi sırayla ve ne kadar sürede çalıştırır?

- Aynı anda tek koşu olduğu için süreler toplanır. Yaklaşık 30 arıza ve 7 hazır birleşim var; her koşuda gönderim yaklaşık 1 dakika, üstüne arızanın süresi ve sonuçların beklenmesi eklenir. Hepsi mi çalışır, yoksa seçilmiş bir küme mi?
- Başarısız bir senaryodan sonra devam eder mi? Yarıda durdurulabilir mi?
- `make test-e2e` hangilerini çalıştırır, ne kadar uzamasına izin verilir?
- Sonuç raporu nasıl görünür?

## Answer

Kullanıcı 29 Aralık 2026'da onayladı.

1. **Kapsam:** Her arıza en az bir koşuda denenir. Toplam 18 koşu: 7 hazır senaryo, ayrı ayrı 4 AI arızası ve 7 yeni hazır senaryo. Tahmini süre 50-55 dakikadır, ölçülmedi. Her arızayı tek tek denemek kabaca 75 dakika sürerdi; yalnızca 7 hazır senaryo birçok arızayı denemezdi.

   | Yeni hazır senaryo | Arızalar |
   |---|---|
   | Zor alıcılar | Telefon kapalı, sabit hat, STOP, spam şikâyeti, bazı kişileri reddetme, tanınmayan hata, izin kapanması |
   | Kapalı kapı | Sırayla ulaşılamama, 401, anlaşılmayan ret |
   | Sessiz provider | Alıp yanıt vermeme; SMS'te webhook hiç gelmez, email'de geç gelir |
   | Reddedilen kampanya | Yalnızca SMS'te kampanyayı reddetme; email sürer |
   | Reddedilen metin | Yalnızca email'de metnin herkeste reddi; SMS sürer |
   | Geç kalan istek | Çok geç işleme |
   | Valkey ölümü | Tek başına, çünkü "gönderim hiç durmaz" sözü yalnızca tek arızada geçerlidir |

   İki ret ayrı koşulardır: iki kanal birlikte kapansaydı "diğer kanal sürer" sözü sınanamazdı.

   Hiçbir koşuda yer almayan arıza `make test`'i düşürür.
2. **Sıra ve hata:** Kısa koşular önce gelir. ✗ veya "denenmedi" çıkınca sıradakine geçilir. Kendiliğinden tekrar yoktur.
3. **Durdurma ve bekleme:** "Durdur" süren koşuyu durdurur, kalanları iptal eder. Ölen yönetici kaldığı koşudan devam eder. Başka kampanya sürüyorsa sıra bekler ve nedenini yazar.
4. **Ekran:** Başlamadan önce koşu sayısı ve tahmini süre, sürerken "5 / 18" ve kalan süre yazar. Bitince geçmişte tek satırdır: en kötü sonuç ve sayılar; açılınca koşular tek tek listelenir. Docker yoksa süreç öldüren koşular "denenmedi" olur ve nedeni yazar.
5. `make test-e2e` yalnızca üç koşu çalıştırır ([Otomatik testler](13-testler.md)).
