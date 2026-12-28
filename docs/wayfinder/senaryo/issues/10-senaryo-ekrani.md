# Senaryo ekranı

Type: prototype
Status: resolved
Blocked by: 03, 09

## Question

Senaryo ekranı nasıl görünür ve nasıl çalışır? Gerçek yığınla, sahte veriyle atılacak bir taslak yapılır.

- Hazır senaryoyu seçme ve arızaları birleştirme (başlangıç, süre, worker sayısı, ölüm anı) aynı ekranda nasıl sade kalır?
- Koşu sırasında: sözler, olay akışı, hangi servisin ayakta olduğu ve kampanyanın sayıları.
- Bitince: ✓ veya ✗, kanıt, kampanyaya ve Grafana'ya bağlantı. Geçmiş koşular ve "Hepsini çalıştır".
- `api` ölüyken ekran ne gösterir? Kampanyanın takip ekranı aynı anda ne der?
- Sayfaya nereden gidilir? Pazarlamacının ekranından açıkça ayrı durmalıdır (D46-D51).

"Koşuyu yöneten parça ve yetkisi" kararından gelenler:

- Docker soketi kullanılamıyorsa ekran nedenini ve düzelten komutu Windows ile Mac/Linux için ayrı, kopyalanabilir gösterir.
- Başlama şartı sağlanmıyorsa neyin beklendiği yazar.
- Koşu sırasında başlatılan başka kampanyanın da arızalardan etkileneceği yazar.

"Provider arızalarının birleştirilmesi" kararından gelenler:

- "Sırasız" webhook yalnızca email'de seçilir.
- Uyarı, arızaların o sırada gönderilen diğer kampanyaları da etkilediğini yazar.

"Sözlerin denetlenmesi ve kanıt" kararından gelenler:

- Dört sonuç vardır: ✗, "denenmedi", "bilinen sınır", ✓. Koşunun genel sonucu en kötüsüdür.
- "Denenmedi" nedenini, izin sözü "ayırt edilemeyen" kişi sayısını yazar.
- Gönderim bittikten sonra koşu bir süre daha sonuç bekler; ekran neyin beklendiğini ve 8 dakikalık sınırı gösterir.

## Answer

28 Aralık 2026'da kullanıcı üç taslaktan **B, Zaman çizgisi**'ni seçti. Taslak: `prototype/scenario-screen` dalı, commit `9f691f9` (push edilmedi). Çalıştırmak için `web/` içinde `npm ci` ve `npm run dev`, sonra `/prototype-scenario?variant=B`. Kod atılacaktır, uygulamaya kopyalanmaz.

**Neden:** Senaryoların sorusu "bu arıza sürerken şu da olursa ne olur" sorusudur. Arızaların çakıştığı an yalnızca zaman çizgisinde doğrudan görünür. Kurulum, koşu ve sonuç aynı çizimdir; kullanıcı tek bir şey öğrenir.

**Kurulum**

- Satırlar: AI, SMS, Email, Webhook, Worker, `api`, Valkey, Postgres. AI satırını ve davranışını [AI arızalarının üretilmesi](12-ai-arizalari.md) kararı ekledi. Satırdaki artı düğmesi yalnızca o satıra uyan arızaları ekler.
- Arıza, başlangıcı ve süresi kadar yer kaplayan bir bloktur. Bloğa basınca altında ayarları açılır: kanal, başlangıç, süre; worker'da sayı ve ölüm anı. Süresi olmayan arıza noktayla başlar.
- Hazır senaryo üstteki listeden seçilir ve blokları yerleştirir. Blok değişince "Kendi senaryom" olur.
- Birlikte denenemeyen arıza kırmızı olur, nedeni yazar ve koşu başlatılamaz.
- Denetlenecek sözler çizginin altında, koşudan önce yazar. Diğer kampanyaların da etkileneceği burada yazar.
- Docker'a erişim yoksa servis satırlarının düğmeleri kapanır; neden ve kopyalanabilir komut (Windows, Mac ve Linux ayrı) üstte durur. Başlama şartı sağlanmıyorsa neyin beklendiği aynı yerde yazar.

**Koşu sürerken**

- Dikey çizgi şimdiki anı gösterir. Kanal satırında dolu çizgi gönderimi, kesik çizgi beklemeyi gösterir; altında nedeni ve sayılar yazar.
- Servisin durumu satır adının yanında yazıyla durur: "Kapalı", "Açılıyor", worker'da "1/3".
- Altta sözler ve olaylar yan yana durur. Süre sözünün yanında geçen süre ve sınır çubukla görünür ("38 sn / 1 dk 30 sn").
- Gönderim bitince neyin beklendiği ve koşunun son arızadan en geç 8 dakika sonra biteceği yazar. Taslaktaki "en fazla 8 dk" metni sınırı koşunun başından sayılıyor gibi gösterir; kopyalanmaz.
- `api` ölüyken ekran canlı kalır, çünkü onu koşu yöneticisi besler. Ekran bunu ve kampanyanın takip ekranının o sırada "Bağlantı koptu, yeniden bağlanılıyor" dediğini yazar. Takip ekranı değişmez, bugün de böyledir.
- Postgres ölüyken sayılar son okunduğu anda kalır ve ekran bunu yazar.

**Bitince**

- Başlıkta genel sonuç vardır. Zaman çizgisi yerinde kalır.
- Bozulan sözler en üsttedir. Her sözde işaret, sonucun adı ("Tutuldu", "Bozuldu", "Denenmedi", "Bilinen sınır") ve kanıt birlikte durur. Bozulan sözde örnek kişilerin kimliği açılır.
- Kampanya ve Grafana bağlantıları ile "Yeni koşu" başlığın yanındadır.
- Geçmiş koşular ve "Hepsini çalıştır" sayfanın altındadır, koşu sürerken görünmez.

**Sayfaya giriş:** Üst menünün sağında, mod etiketinin yanında "Senaryo modu" bağlantısı vardır. Pazarlamacının adımlarında yer almaz.

**Telefon:** Zaman çizgisi kendi içinde yana kayar, sayfa kaymaz. Kabul edilen bedel budur; ekran masaüstü önceliklidir.

**Elenenler**

- **A, Liste:** Arızalar listeden işaretlenir. Bulması en kolayıdır, ama liste uzundur ve arızaların çakıştığı an görünmez.
- **C, Rapor:** Senaryo cümleyle yazılır. Kanıtı en iyi anlatan taslaktır, ama servislerin durumu ve genel akış zor görünür. Süre çubuğu ve yazılı sonuç adı buradan alındı.

**Taslakta olmayanlar:** AI satırı ve AI arızaları, "Hepsini çalıştır"ın ilerlemesi ve birkaç kişi arızası (spam şikâyeti, bazı kişileri reddetme, metnin herkeste reddi, tanınmayan hata). Taslaktaki Docker komutları temsilîdir.
