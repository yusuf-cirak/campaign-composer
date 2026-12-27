# Provider arızalarının birleştirilmesi

Type: grilling
Status: open
Blocked by: 03

## Question

Mock provider'ın bugünkü `POST /admin/scenario` sözleşmesi koşulara yeter mi?

- Bugün yanıtlar bir kez kullanılan listedir. Koşu ise "30 saniye boyunca 503" veya "sırayla 429 ve 500" ister. Süreli ve sıralı arıza nasıl tanımlanır?
- Worker, `api` veya mock provider aynı anda ölürken bu tanım nasıl korunur? Mock yeniden açılınca senaryoyu unutur.
- Webhook (geç, çift, sırasız, kayıp) ve kişi sonuçları aynı koşuda nasıl birleşir?
- Koşu bitince veya yarıda kalınca rastgele akışa dönüş nasıl garanti edilir? Kampanyanın bekleyen kişileri kaldıysa ne olur?
- D59 korunur: mock provider uygulama kodunu paylaşmaz ve `/admin` dışarı açılmaz.
- Yönetici ölürse süresi dolan provider arızası kendiliğinden biter mi? Öneri: Docker kapısındaki gibi süreyi arızayı uygulayan taraf sayar.

"Worker'ın ölüm anını yakalama" kararından gelenler:

- Provider isteği **kabul etmeden** ve **kabul ettikten sonra** bekletebilmeli, yönetici "bırak" diyebilmelidir. Kabul etmeden beklerken bağlantı koparsa isteği kabul etmemelidir. Bugün yalnızca kabul edip hiç yanıt vermeme (`no_reply`) var.
- Yönetici "istek geldi, bekliyor" bilgisini ve hangi `batch_id` olduğunu nasıl öğrenir?

"Koşunun kaydı ve olay akışı" kararından gelenler:

- Arızanın kimliği ve kesin bitiş saati vardır; aynı kimlik ikinci kez etki etmez.
- Yönetici arızanın başlayıp bittiğini, ilk 429/503/500 yanıtını ve provider'a sorulan soruları provider'dan okuyabilmelidir.
