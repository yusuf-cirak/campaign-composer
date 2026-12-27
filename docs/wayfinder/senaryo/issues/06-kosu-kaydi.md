# Koşunun kaydı ve olay akışı

Type: grilling
Status: resolved
Blocked by: 04

## Question

Koşu, arızalar, olaylar ve sonuçlar nerede tutulur ve ekrana nasıl gelir?

- Postgres veya Valkey ölüyken olaylar nereye yazılır? Container yeniden oluşunca geçmiş kalmalı mı, `docker compose down -v` ile silinmeli mi?
- Ekran, `api` ölüyken canlı akışı nereden alır? Mevcut SSE sözleşmesiyle (D26, D52) aynı biçim kullanılabilir mi?
- Hangi olaylar gösterilir? "Servis geri geldi" ile "gönderim devam etti" ayrı görünür.
- Bu olaylar nereden okunur: Postgres durumu, mock provider, Docker, metrikler?
- Kaç koşu saklanır?

"Koşuyu yöneten parça ve yetkisi" kararından gelenler:

- Yönetici ölünce koşu kayıttan sürer. Kayıt, her adım yapılmadan önce mi sonra mı yazılır? Arıza verilip kaydı yazılmadan ölen yönetici aynı arızayı ikinci kez verebilir.
- Kapının öldürme ve geri açma olayları kayda nasıl girer, yönetici o sırada kapalıysa?

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **Kaydın yeri:** Her koşu, yöneticinin kendi volume'unda tek bir metin dosyasıdır; her olay sona eklenen bir satırdır. Postgres ve Valkey koşuda ölebildiği için kayıt onlarda durmaz. Yeni kütüphane gerekmez, yarım yazılmış son satır okurken atlanır. Container yeniden oluşunca geçmiş kalır, `docker compose down -v` Postgres'le birlikte siler.
2. **Yönetici arıza verirken ölürse:** Her adım yapılmadan önce "yapılacak", yapıldıktan sonra "yapıldı" diye yazılır. Yarım kalan adım açılışta gerçek duruma bakılarak tamamlanır:
   - Süreç ölümü: Docker'daki son ölüm saati "yapılacak" kaydından sonraysa arıza verilmiştir. Kapının olayları da yönetici yokken böyle sonradan okunur (son ölüm ve son açılış saati).
   - Provider arızası: Her arızanın kimliği ve kesin bitiş saati vardır, aynı kimlik ikinci kez etki etmez.
   - Kampanya açma, başlatma, iptal: API tekrara karşı korur (D40).
   - Anlaşılamayan durum "denenmedi" olur. Kayıt yazılamıyorsa yeni arıza verilmez.
3. **Akış:** Koşu ekranı bütün verisini, kampanya sayıları dahil, yalnızca yöneticiden alır; yönetici Postgres'i ve provider'ı doğrudan okur. Biçim D52'dekidir: açılışta ve her değişiklikte tam durum, 15 saniyede bir sinyal. Yeniden bağlanma mantığı ortaktır. Postgres ölüyken sayılar son halinde, saatiyle kalır.
4. **Olaylar** yalnızca dönüm noktalarıdır:

   | Kaynak | Olaylar |
   |---|---|
   | Yönetici | Koşu başladı, arıza verildi, söz denetlendi, koşu bitti |
   | Docker kapısı | Servis öldü, container açıldı, servis hazır |
   | Provider | Arıza başladı ve bitti, ilk 429/503/500, provider'a soruldu |
   | Postgres | İş yarım kaldı, lider değişti, iş kurtarıldı, kanal bekliyor, gönderim yeniden başladı, kanal bitti |

   "Container açıldı", "servis hazır" ve "gönderim yeniden başladı" ayrı olaylardır. Metrikler kaynak değildir, 15 saniye geriden gelir. Postgres saniyede bir okunur; oradan gelen olay saatleri yaklaşık 1 saniye sapabilir.
5. **Kanıt dosyanın içindedir,** çünkü kampanyanın kişi kayıtları bir hafta sonra silinir. Telefon, email ve isim yazılmaz; kişi yalnızca `delivery` kimliğiyle geçer. Söz başına en fazla 20 örnek ve toplam sayı saklanır.
6. **Saklama:** Son 100 koşu. Bilgisayardaki her tarayıcı bütün koşuları görür; kampanyaya giden bağlantı yalnızca koşuyu başlatan tarayıcıda görünür (D23).
