# Senaryo ekranı

Type: prototype
Status: open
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
