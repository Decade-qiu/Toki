// English keys correspond to the SwiftUI labels. Chinese copy is supplied at the call site.
enum ProxyLabels {
    static let languages = ["ja", "ko", "es", "fr", "de", "pt", "ru", "it"]

    static func localize(_ key: String, language: String) -> String {
        guard let index = languages.firstIndex(of: language),
            let row = labels[key], row.indices.contains(index)
        else { return key }
        return row[index]
    }

    static let labels: [String: [String]] = [
        "Active": ["稼働中", "실행 중", "Activo", "Actif", "Aktiv", "Ativo", "Активно", "Attivo"],
        "Active rules": ["有効なルール", "활성 규칙", "Reglas activas", "Règles actives", "Aktive Regeln", "Regras ativas", "Активные правила", "Regole attive"],
        "Activity": ["履歴", "활동", "Actividad", "Activité", "Aktivität", "Atividade", "События", "Attività"],
        "Add a node and enable an app with a rule.": [
            "接続先を追加し、ルールのあるアプリを有効にしてください。", "서버를 추가하고 규칙이 있는 앱을 켜세요.", "Añade un servidor y activa una app con reglas.",
            "Ajoutez un serveur et activez une app avec une règle.", "Server hinzufügen und eine App mit Regel aktivieren.",
            "Adicione um servidor e ative um app com regra.", "Добавьте сервер и включите приложение с правилом.",
            "Aggiungi un server e attiva un’app con una regola.",
        ],
        "Add a proxy endpoint, then choose an app and its TCP rules.": [
            "接続先を追加し、アプリとTCPルールを選びます。", "서버 추가 후 앱과 TCP 규칙을 선택하세요.", "Añade un servidor y elige una app y sus reglas TCP.",
            "Ajoutez un serveur, puis choisissez une app et ses règles TCP.", "Server hinzufügen, dann App und TCP-Regeln wählen.",
            "Adicione um servidor e escolha o app e as regras TCP.", "Добавьте сервер, выберите приложение и правила TCP.",
            "Aggiungi un server, poi scegli app e regole TCP.",
        ],
        "Add app": ["アプリを追加", "앱 추가", "Añadir app", "Ajouter une app", "App hinzufügen", "Adicionar app", "Добавить приложение", "Aggiungi app"],
        "Add endpoint": [
            "接続先を追加", "엔드포인트 추가", "Añadir servidor", "Ajouter un serveur", "Server hinzufügen", "Adicionar servidor", "Добавить сервер", "Aggiungi server",
        ],
        "Add rule": ["ルールを追加", "규칙 추가", "Añadir regla", "Ajouter une règle", "Regel hinzufügen", "Adicionar regra", "Добавить правило", "Aggiungi regola"],
        "All TCP": ["すべてのTCP", "모든 TCP", "Todo TCP", "Tout TCP", "Alle TCP-Ports", "Todo TCP", "Все TCP", "Tutto TCP"],
        "All apps": ["全アプリ", "모든 앱", "Todas las apps", "Toutes les apps", "Alle Apps", "Todos os apps", "Все приложения", "Tutte le app"],
        "All events": ["全イベント", "모든 이벤트", "Todo", "Tout", "Alle Ereignisse", "Tudo", "Все события", "Tutti gli eventi"],
        "Allow ProxyBridge in System Settings.": [
            "システム設定でProxyBridgeを許可してください。", "시스템 설정에서 ProxyBridge를 허용하세요.", "Autoriza ProxyBridge en Ajustes del Sistema.",
            "Autorisez ProxyBridge dans Réglages Système.", "ProxyBridge in den Systemeinstellungen erlauben.",
            "Autorize o ProxyBridge nos Ajustes do Sistema.", "Разрешите ProxyBridge в системных настройках.",
            "Autorizza ProxyBridge nelle impostazioni di sistema.",
        ],
        "App default": ["アプリの既定値", "앱 기본값", "De la app", "Selon l’app", "App-Standard", "Do app", "Как в приложении", "Come nell’app"],
        "App not found": [
            "アプリが見つかりません", "앱을 찾을 수 없음", "App no encontrada", "App introuvable", "App nicht gefunden", "App não encontrado", "Приложение не найдено",
            "App non trovata",
        ],
        "App settings": [
            "アプリ設定", "앱 설정", "Ajustes de app", "Réglages de l’app", "App-Einstellungen", "Ajustes do app", "Настройки приложения", "Impostazioni app",
        ],
        "Apps": ["アプリ", "앱", "Apps", "Apps", "Apps", "Apps", "Приложения", "App"],
        "Assign another endpoint to linked apps first.": [
            "先に別の接続先を割り当ててください。", "연결된 앱에 다른 서버를 지정하세요.", "Asigna otro servidor a las apps vinculadas.", "Réaffectez les apps liées à un autre serveur.",
            "Den verknüpften Apps zuerst einen anderen Server zuweisen.", "Atribua outro servidor aos apps vinculados.",
            "Сначала смените сервер у связанных приложений.", "Assegna un altro server alle app collegate.",
        ],
        "Authentication": ["認証", "인증", "Autenticación", "Authentification", "Authentifizierung", "Autenticação", "Авторизация", "Autenticazione"],
        "Authorized": ["許可済み", "승인됨", "Autorizada", "Autorisée", "Autorisiert", "Autorizada", "Разрешено", "Autorizzata"],
        "Available apps": [
            "利用可能なアプリ", "사용 가능한 앱", "Apps disponibles", "Apps disponibles", "Verfügbare Apps", "Apps disponíveis", "Доступные приложения", "App disponibili",
        ],
        "Awaiting approval": [
            "許可待ち", "승인 대기 중", "Esperando permiso", "En attente", "Warte auf Freigabe", "Aguardando autorização", "Ожидание разрешения",
            "In attesa di conferma",
        ],
        "Back": ["戻る", "뒤로", "Atrás", "Retour", "Zurück", "Voltar", "Назад", "Indietro"],
        "Cancel": ["キャンセル", "취소", "Cancelar", "Annuler", "Abbrechen", "Cancelar", "Отмена", "Annulla"],
        "Cannot read or save proxy.json. Check the file and permissions.": [
            "proxy.jsonの読み書き権限を確認してください。", "proxy.json 파일과 권한을 확인하세요.", "Revisa proxy.json y sus permisos.", "Vérifiez proxy.json et ses permissions.",
            "proxy.json und Zugriffsrechte prüfen.", "Verifique proxy.json e suas permissões.", "Проверьте proxy.json и права доступа.",
            "Controlla proxy.json e i permessi.",
        ],
        "Check ProxyBridge settings": [
            "ProxyBridge 設定を確認", "ProxyBridge 설정 확인", "Revisar ProxyBridge", "Vérifier ProxyBridge", "ProxyBridge prüfen", "Verificar ProxyBridge",
            "Проверить ProxyBridge", "Verifica ProxyBridge",
        ],
        "Check ProxyBridge version, rules and extension permissions.": [
            "ProxyBridgeのバージョン、ルールと拡張機能の権限を確認してください。", "ProxyBridge 버전, 규칙, 확장 권한을 확인하세요.", "Revisa la versión de ProxyBridge, las reglas y los permisos.",
            "Vérifiez la version de ProxyBridge, les règles et les autorisations.", "ProxyBridge-Version, Regeln und Erweiterungsrechte prüfen.",
            "Verifique a versão do ProxyBridge, regras e permissões.", "Проверьте версию ProxyBridge, правила и права расширения.",
            "Verifica versione di ProxyBridge, regole e permessi.",
        ],
        "Check again": ["再確認", "다시 확인", "Revisar", "Revérifier", "Erneut prüfen", "Verificar novamente", "Проверить снова", "Ricontrolla"],
        "Check credentials": [
            "認証情報を確認", "인증 정보 확인", "Revisar acceso", "Vérifier l’accès", "Zugang prüfen", "Verificar acesso", "Проверить вход", "Verifica accesso",
        ],
        "Check credentials and Keychain access.": [
            "認証情報とキーチェーンの権限を確認してください。", "인증 정보와 키체인 접근 권한을 확인하세요.", "Revisa las credenciales y el acceso al llavero.",
            "Vérifiez les identifiants et l’accès au trousseau.", "Zugangsdaten und Schlüsselbundzugriff prüfen.",
            "Verifique as credenciais e o acesso às Chaves.", "Проверьте данные входа и доступ к связке ключей.",
            "Verifica credenziali e accesso al portachiavi.",
        ],
        "Check the app and selected helpers.": [
            "アプリと選択した補助プロセスを確認してください。", "앱과 선택한 보조 프로세스를 확인하세요.", "Revisa la app y sus procesos auxiliares.", "Vérifiez l’app et ses processus auxiliaires.",
            "App und gewählte Hilfsprozesse prüfen.", "Verifique o app e os processos auxiliares.", "Проверьте приложение и вспомогательные процессы.",
            "Controlla l’app e i processi ausiliari.",
        ],
        "Check the name, host and port (1–65535).": [
            "名前、ホスト、ポート（1–65535）を確認してください。", "이름, 호스트, 포트(1–65535)를 확인하세요.", "Revisa nombre, host y puerto (1–65535).",
            "Vérifiez le nom, l’hôte et le port (1–65535).", "Name, Host und Port (1–65535) prüfen.", "Verifique nome, host e porta (1–65535).",
            "Проверьте имя, хост и порт (1–65535).", "Controlla nome, host e porta (1–65535).",
        ],
        "Checked on start": ["起動時に確認", "시작 시 확인", "Al iniciar", "Au démarrage", "Beim Start", "Ao iniciar", "При запуске", "All’avvio"],
        "Checking…": ["確認中…", "확인 중…", "Verificando…", "Vérification…", "Prüfung…", "Verificando…", "Проверка…", "Verifica…"],
        "Choose an app in Finder…": [
            "Finderで選択…", "Finder에서 앱 선택…", "Elegir en Finder…", "Choisir dans le Finder…", "Im Finder auswählen…", "Escolher no Finder…", "Выбрать в Finder…",
            "Scegli nel Finder…",
        ],
        "Clear": ["消去", "지우기", "Borrar", "Effacer", "Leeren", "Limpar", "Очистить", "Cancella"],
        "Comma-separated IPs and ports, ranges such as 8000-8080, or * for all. DNS and loopback excluded.": [
            "IPとポートはカンマ区切り。範囲は8000-8080、すべては *。DNSとループバックは対象外です。", "IP와 포트는 쉼표로 구분하며 범위는 8000-8080, 전체는 *입니다. DNS와 루프백은 제외됩니다.",
            "Separa IP y puertos con comas. Admite 8000-8080 o * para todos. Excluye DNS y loopback.",
            "Séparez IP et ports par des virgules. Plage 8000-8080 ou * pour tout. DNS et boucle locale exclus.",
            "IPs und Ports mit Kommas trennen. Bereiche wie 8000-8080 oder * für alle. Ohne DNS und Loopback.",
            "Separe IPs e portas por vírgulas. Use 8000-8080 ou * para todas. DNS e loopback excluídos.",
            "IP и порты через запятую, диапазон 8000-8080 или * для всех. Без DNS и loopback.",
            "IP e porte separati da virgole, intervalli 8000-8080 o * per tutti. DNS e loopback esclusi.",
        ],
        "Configuration saved": [
            "設定を保存しました", "설정 저장됨", "Ajustes guardados", "Réglages enregistrés", "Gespeichert", "Ajustes salvos", "Настройки сохранены", "Impostazioni salvate",
        ],
        "Configured": ["追加済み", "추가됨", "Añadida", "Ajoutée", "Hinzugefügt", "Adicionado", "Добавлено", "Aggiunta"],
        "Configured apps": [
            "設定済みアプリ", "설정된 앱", "Apps configuradas", "Apps configurées", "Konfigurierte Apps", "Apps configurados", "Настроенные приложения", "App configurate",
        ],
        "Connections": ["接続数", "연결 수", "Conexiones", "Connexions", "Verbindungen", "Conexões", "Подключения", "Connessioni"],
        "Copied": ["コピー済み", "복사됨", "Copiado", "Copié", "Kopiert", "Copiado", "Скопировано", "Copiato"],
        "Copy destination": [
            "接続先をコピー", "대상 주소 복사", "Copiar destino", "Copier la destination", "Ziel kopieren", "Copiar destino", "Копировать адрес назначения",
            "Copia destinazione",
        ],
        "Copy diagnostics": [
            "診断情報をコピー", "진단 복사", "Copiar diagnóstico", "Copier le diagnostic", "Diagnose kopieren", "Copiar diagnóstico", "Копировать отчёт", "Copia diagnosi",
        ],
        "Counts each TCP connection reported by ProxyBridge during this session.": [
            "このセッションで ProxyBridge が報告した TCP 接続の累計です。", "이번 세션에서 ProxyBridge가 보고한 TCP 연결의 누계입니다.",
            "Suma las conexiones TCP que ProxyBridge registra en esta sesión.", "Compte chaque connexion TCP signalée par ProxyBridge pendant cette session.",
            "Zählt jede von ProxyBridge in dieser Sitzung gemeldete TCP-Verbindung.", "Conta cada conexão TCP informada pelo ProxyBridge nesta sessão.",
            "Учитывает все TCP-подключения, о которых сообщил ProxyBridge за этот сеанс.",
            "Conta ogni connessione TCP segnalata da ProxyBridge in questa sessione.",
        ],
        "Credentials are kept in Keychain. Use only trusted networks and servers. Proxy authentication is unencrypted.": [
            "パスワードはキーチェーンに保存。認証は暗号化されないため、信頼できるネットワークとサーバーのみ使用してください。", "암호는 키체인에 저장됩니다. 인증은 암호화되지 않으므로 신뢰하는 네트워크와 서버만 사용하세요.",
            "Contraseña en el llavero. La autenticación no se cifra. Usa solo redes y servidores de confianza.",
            "Mot de passe dans le trousseau. Authentification non chiffrée. Utilisez des réseaux et serveurs fiables.",
            "Passwort im Schlüsselbund. Anmeldung unverschlüsselt. Nur vertrauenswürdige Netze und Server nutzen.",
            "Senha nas Chaves. Autenticação sem criptografia. Use apenas redes e servidores confiáveis.",
            "Пароль в связке ключей. Авторизация не шифруется. Используйте доверенные сети и серверы.",
            "Password nel portachiavi. Autenticazione non cifrata. Usa solo reti e server fidati.",
        ],
        "Current session": ["現在のセッション", "현재 세션", "Sesión actual", "Session actuelle", "Aktuelle Sitzung", "Sessão atual", "Текущий сеанс", "Sessione attuale"],
        "Default": ["既定", "기본", "Principal", "Par défaut", "Standard", "Padrão", "Основной", "Predefinito"],
        "Default for new apps": [
            "新しいアプリの既定値", "새 앱의 기본값", "Predeterminado para apps nuevas", "Par défaut pour les nouvelles apps", "Standard für neue Apps",
            "Padrão para novos apps", "Основной для новых приложений", "Predefinito per nuove app",
        ],
        "Defaults": ["既定値", "기본값", "Valores por defecto", "Valeurs par défaut", "Standardwerte", "Padrões", "По умолчанию", "Valori predefiniti"],
        "Disabled": ["無効", "비활성화", "Desactivada", "Désactivée", "Deaktiviert", "Desativada", "Отключено", "Disattivata"],
        "Duplicate": ["複製", "복제", "Duplicar", "Dupliquer", "Duplizieren", "Duplicar", "Дублировать", "Duplica"],
        "Edit": ["編集", "편집", "Editar", "Modifier", "Bearbeiten", "Editar", "Изменить", "Modifica"],
        "Edit endpoint": [
            "接続先を編集", "엔드포인트 편집", "Editar servidor", "Modifier le serveur", "Server bearbeiten", "Editar servidor", "Изменить сервер", "Modifica server",
        ],
        "Enable": ["有効化", "활성화", "Activar", "Activer", "Aktivieren", "Ativar", "Включить", "Attiva"],
        "Enabled": ["有効", "활성화됨", "Activada", "Activée", "Aktiviert", "Ativada", "Включено", "Attiva"],
        "Enabled rules overlap. Check IPs and ports.": [
            "ルールが重複しています。IPとポートを確認してください。", "규칙이 겹칩니다. IP와 포트를 확인하세요.", "Reglas solapadas. Revisa IP y puertos.", "Règles en conflit. Vérifiez IP et ports.",
            "Regeln überschneiden sich. IPs und Ports prüfen.", "Regras sobrepostas. Verifique IPs e portas.", "Правила пересекаются. Проверьте IP и порты.",
            "Regole sovrapposte. Controlla IP e porte.",
        ],
        "Endpoint": ["接続先", "엔드포인트", "Servidor", "Serveur", "Server", "Servidor", "Сервер", "Server"],
        "Endpoint unavailable": [
            "接続先が利用できません", "엔드포인트 사용 불가", "Servidor no disponible", "Serveur indisponible", "Server nicht erreichbar", "Servidor indisponível",
            "Сервер недоступен", "Server non disponibile",
        ],
        "Endpoints": ["接続先", "엔드포인트", "Servidores", "Serveurs", "Server", "Servidores", "Серверы", "Server"],
        "Enter IP addresses separated by commas or *.": [
            "IPをカンマで区切るか * を入力してください。", "IP를 쉼표로 구분하거나 *를 입력하세요.", "Introduce IP separadas por comas o *.", "Saisissez des IP séparées par des virgules ou *.",
            "IPs durch Kommas trennen oder * eingeben.", "Informe IPs separados por vírgulas ou *.", "Введите IP через запятую или *.",
            "Inserisci IP separati da virgole o *.",
        ],
        "Errors": ["エラー", "오류", "Errores", "Erreurs", "Fehler", "Erros", "Ошибки", "Errori"],
        "Forwarding started": [
            "転送開始", "전달 시작", "Reenvío iniciado", "Transfert démarré", "Weiterleitung gestartet", "Encaminhamento iniciado", "Перенаправление запущено",
            "Inoltro avviato",
        ],
        "Forwarding stopped": [
            "転送停止", "전달 중지", "Reenvío detenido", "Transfert arrêté", "Weiterleitung beendet", "Encaminhamento parado", "Перенаправление остановлено",
            "Inoltro interrotto",
        ],
        "Get ProxyBridge": [
            "ProxyBridgeを入手", "ProxyBridge 받기", "Obtener ProxyBridge", "Obtenir ProxyBridge", "ProxyBridge laden", "Obter ProxyBridge", "Скачать ProxyBridge",
            "Scarica ProxyBridge",
        ],
        "Helper processes": [
            "補助プロセス", "보조 프로세스", "Procesos auxiliares", "Processus auxiliaires", "Hilfsprozesse", "Processos auxiliares", "Вспомогательные процессы",
            "Processi ausiliari",
        ],
        "Host": ["ホスト", "호스트", "Host", "Hôte", "Host", "Host", "Хост", "Host"],
        "Import a fixed server as a copy. PAC scripts and system settings are left untouched.": [
            "固定サーバーをコピーします。PACは実行せず、システム設定も変更しません。", "고정 서버를 복사합니다. PAC 실행이나 시스템 변경은 없습니다.", "Copia un servidor fijo sin ejecutar PAC ni cambiar el sistema.",
            "Copie d’un serveur fixe sans exécuter de PAC ni modifier le système.", "Festen Server kopieren. Kein PAC-Aufruf, keine Systemänderung.",
            "Copia um servidor fixo sem executar PAC nem alterar o sistema.", "Копия фиксированного сервера без запуска PAC и изменения системы.",
            "Copia un server fisso senza eseguire PAC o modificare il sistema.",
        ],
        "Import from Clash": [
            "Clash からノードを取り込む", "Clash에서 노드 가져오기", "Importar desde Clash", "Importer depuis Clash", "Aus Clash importieren", "Importar do Clash",
            "Импорт из Clash", "Importa da Clash",
        ],
        "Import & Configure": [
            "取り込んで自動設定", "가져오기 및 자동 설정", "Importar y configurar", "Importer et configurer", "Importieren & einrichten", "Importar e configurar",
            "Импортировать и настроить", "Importa e configura",
        ],
        "Import macOS proxy": [
            "macOSのプロキシを読み込む", "macOS 프록시 가져오기", "Importar proxy de macOS", "Importer le proxy macOS", "macOS-Proxy importieren", "Importar proxy do macOS",
            "Импорт прокси macOS", "Importa proxy macOS",
        ],
        "Install ProxyBridge to start forwarding.": [
            "転送にはProxyBridgeが必要です。", "전달하려면 ProxyBridge를 설치하세요.", "Instala ProxyBridge para iniciar el reenvío.", "Installez ProxyBridge pour le transfert.",
            "Zum Weiterleiten ProxyBridge installieren.", "Instale o ProxyBridge para encaminhar.", "Установите ProxyBridge для перенаправления.",
            "Installa ProxyBridge per l’inoltro.",
        ],
        "Installed apps with a selectable bundle ID. Helper processes may use a different ID. Routing is not verified for every app.": [
            "アプリIDで選択できます。補助プロセスのIDは異なる場合があります。転送はアプリごとに確認してください。", "앱 ID로 선택합니다. 보조 프로세스의 ID가 다를 수 있으니 앱별로 확인하세요.",
            "Apps por ID. Los procesos auxiliares pueden tener otro ID. Verifica cada app.",
            "Apps par identifiant. Les processus auxiliaires peuvent avoir un autre identifiant. Vérifiez chaque app.",
            "Apps nach Bundle-ID. Hilfsprozesse haben teils eigene IDs. Weiterleitung je App prüfen.",
            "Apps por ID. Processos auxiliares podem ter outro ID. Verifique cada app.",
            "Выбор по ID. У вспомогательных процессов ID может отличаться. Проверьте каждое приложение.",
            "App per ID. I processi ausiliari possono avere ID diversi. Verifica ogni app.",
        ],
        "Invalid ProxyBridge signature.": [
            "ProxyBridgeの署名が無効です。", "ProxyBridge 서명이 유효하지 않습니다.", "Firma de ProxyBridge no válida.", "Signature de ProxyBridge invalide.",
            "Ungültige ProxyBridge-Signatur.", "Assinatura do ProxyBridge inválida.", "Неверная подпись ProxyBridge.", "Firma di ProxyBridge non valida.",
        ],
        "Invalid proxy configuration.": [
            "プロキシ設定が無効です。", "프록시 설정이 잘못되었습니다.", "Configuración no válida.", "Configuration non valide.", "Ungültige Konfiguration.", "Configuração inválida.",
            "Неверная конфигурация.", "Configurazione non valida.",
        ],
        "Last session": ["前回のセッション", "이전 세션", "Última sesión", "Dernière session", "Letzte Sitzung", "Última sessão", "Последний сеанс", "Ultima sessione"],
        "Location": ["場所", "위치", "Ubicación", "Emplacement", "Speicherort", "Local", "Путь", "Posizione"],
        "Multiple endpoints": [
            "複数の接続先", "여러 엔드포인트", "Varios servidores", "Plusieurs serveurs", "Mehrere Server", "Vários servidores", "Несколько серверов", "Più server",
        ],
        "Name": ["名前", "이름", "Nombre", "Nom", "Name", "Nome", "Имя", "Nome"],
        "Needs attention": ["要確認", "확인 필요", "Revisar", "À vérifier", "Prüfen", "Verificar", "Требует внимания", "Da verificare"],
        "Network extension": [
            "ネットワーク拡張", "네트워크 확장", "Extensión de red", "Extension réseau", "Netzwerkerweiterung", "Extensão de rede", "Сетевое расширение",
            "Estensione di rete",
        ],
        "No apps found": ["アプリがありません", "앱 없음", "Sin apps", "Aucune app", "Keine Apps gefunden", "Nenhum app", "Нет приложений", "Nessuna app"],
        "No events yet.": [
            "履歴はありません。", "이벤트가 없습니다.", "Sin eventos.", "Aucun événement.", "Keine Ereignisse.", "Nenhum evento.", "Нет событий.", "Nessun evento.",
        ],
        "No fixed system proxy found.": [
            "固定プロキシがありません。", "고정 프록시가 없습니다.", "No hay un proxy fijo.", "Aucun proxy fixe.", "Kein fester Proxy gefunden.", "Nenhum proxy fixo.",
            "Постоянный прокси не найден.", "Nessun proxy fisso.",
        ],
        "Not detected": ["未検出", "감지 안 됨", "No detectado", "Non détecté", "Nicht erkannt", "Não detectado", "Не обнаружено", "Non rilevato"],
        "Only the latest {count} events across all apps are kept.": [
            "全アプリで直近 {count} 件のイベントのみ保持します。", "모든 앱에서 최근 이벤트 {count}개만 보관합니다.", "Solo se conservan los últimos {count} eventos de todas las apps.",
            "Seuls les {count} derniers événements de toutes les apps sont conservés.", "Nur die letzten {count} Ereignisse aller Apps werden gespeichert.",
            "Apenas os últimos {count} eventos de todos os apps são mantidos.", "Хранятся только последние {count} событий по всем приложениям.",
            "Vengono conservati solo gli ultimi {count} eventi di tutte le app.",
        ],
        "Open": ["実行中", "실행 중", "Abierta", "Ouverte", "Geöffnet", "Aberto", "Запущено", "Aperta"],
        "Open System Settings": [
            "システム設定を開く", "시스템 설정 열기", "Abrir ajustes del sistema", "Ouvrir Réglages Système", "Systemeinstellungen öffnen", "Abrir Ajustes do Sistema",
            "Открыть системные настройки", "Apri impostazioni di sistema",
        ],
        "Open app": ["アプリを開く", "앱 열기", "Abrir app", "Ouvrir l’app", "App öffnen", "Abrir app", "Открыть приложение", "Apri app"],
        "Other apps": ["その他のアプリ", "기타 앱", "Otras apps", "Autres apps", "Weitere Apps", "Outros apps", "Другие приложения", "Altre app"],
        "Parse Clash connections": [
            "Clash 接続統計を解析", "Clash 연결 통계 분석", "Analizar conexiones de Clash", "Analyser les connexions Clash", "Clash-Verbindungen auswerten",
            "Analisar conexões do Clash", "Анализировать подключения Clash", "Analizza connessioni Clash",
        ],
        "Password": ["パスワード", "암호", "Contraseña", "Mot de passe", "Passwort", "Senha", "Пароль", "Password"],
        "Port": ["ポート", "포트", "Puerto", "Port", "Port", "Porta", "Порт", "Porta"],
        "Presets": ["プリセット", "프리셋", "Plantillas", "Préréglages", "Vorlagen", "Modelos", "Шаблоны", "Modelli"],
        "Probe interval": ["テスト間隔", "확인 간격", "Intervalo", "Intervalle", "Prüfintervall", "Intervalo", "Интервал", "Intervallo"],
        "Protocol": ["プロトコル", "프로토콜", "Protocolo", "Protocole", "Protokoll", "Protocolo", "Протокол", "Protocollo"],
        "Protocol error": [
            "プロトコルエラー", "프로토콜 오류", "Error de protocolo", "Erreur de protocole", "Protokollfehler", "Erro de protocolo", "Ошибка протокола", "Errore protocollo",
        ],
        "Proxy endpoints": ["プロキシ接続先", "프록시 서버", "Servidores proxy", "Serveurs proxy", "Proxyserver", "Servidores proxy", "Прокси-серверы", "Server proxy"],
        "Proxy engine": ["プロキシエンジン", "프록시 엔진", "Motor de proxy", "Moteur du proxy", "Proxy-Dienst", "Motor do proxy", "Служба прокси", "Motore proxy"],
        "Proxy off": ["プロキシ停止中", "프록시 꺼짐", "Proxy inactivo", "Proxy désactivé", "Proxy aus", "Proxy desligado", "Прокси выключен", "Proxy disattivato"],
        "Proxy running": ["プロキシ実行中", "프록시 실행 중", "Proxy activo", "Proxy activé", "Proxy aktiv", "Proxy ativo", "Прокси активен", "Proxy attivo"],
        "Quit the other ProxyBridge controller first.": [
            "他のProxyBridgeを終了してください。", "다른 ProxyBridge 인스턴스를 종료하세요.", "Cierra la otra instancia de ProxyBridge.", "Quittez l’autre instance de ProxyBridge.",
            "Andere ProxyBridge-Instanz beenden.", "Feche a outra instância do ProxyBridge.", "Закройте другой экземпляр ProxyBridge.",
            "Chiudi l’altra istanza di ProxyBridge.",
        ],
        "Re-enter the password for this server.": [
            "パスワードを再入力してください。", "이 서버의 암호를 다시 입력하세요.", "Vuelve a introducir la contraseña.", "Saisissez à nouveau le mot de passe.",
            "Passwort erneut eingeben.", "Digite a senha novamente.", "Введите пароль ещё раз.", "Reinserisci la password.",
        ],
        "Refused": ["接続拒否", "거부됨", "Rechazado", "Refusé", "Abgelehnt", "Recusado", "Отказ", "Rifiutata"],
        "Remove": ["削除", "삭제", "Eliminar", "Supprimer", "Entfernen", "Remover", "Удалить", "Rimuovi"],
        "Remove app?": [
            "アプリを削除しますか？", "앱을 제거할까요?", "¿Eliminar app?", "Retirer l’app ?", "App entfernen?", "Remover app?", "Убрать приложение?", "Rimuovere l’app?",
        ],
        "Remove this endpoint?": [
            "接続先を削除しますか？", "서버를 제거할까요?", "¿Eliminar servidor?", "Supprimer ce serveur ?", "Server entfernen?", "Remover servidor?", "Удалить сервер?",
            "Rimuovere il server?",
        ],
        "Retry": ["再試行", "다시 시도", "Reintentar", "Réessayer", "Wiederholen", "Tentar de novo", "Повторить", "Riprova"],
        "Route apps individually": [
            "アプリごとに設定", "앱별 프록시 설정", "Proxy por aplicación", "Proxy par application", "Proxy je App", "Proxy por app", "Прокси для приложений", "Proxy per app",
        ],
        "Route via": ["転送先", "경유지", "Enviar por", "Acheminer via", "Über", "Encaminhar via", "Через", "Inoltra tramite"],
        "Rule cleanup unconfirmed. Check ProxyBridge before restarting Toki.": [
            "ルールの削除を確認できません。ProxyBridgeを確認しTokiを再起動してください。", "규칙 해제를 확인하지 못했습니다. ProxyBridge 확인 후 Toki를 다시 시작하세요.",
            "No se confirmó la limpieza. Comprueba ProxyBridge antes de reiniciar Toki.",
            "Suppression non confirmée. Vérifiez ProxyBridge avant de relancer Toki.", "Löschen unbestätigt. ProxyBridge vor Toki-Neustart prüfen.",
            "Limpeza não confirmada. Verifique o ProxyBridge antes de reiniciar o Toki.",
            "Удаление правил не подтверждено. Проверьте ProxyBridge перед перезапуском Toki.",
            "Rimozione non confermata. Verifica ProxyBridge prima di riavviare Toki.",
        ],
        "Rules": ["ルール", "규칙", "Reglas", "Règles", "Regeln", "Regras", "Правила", "Regole"],
        "Rules applied": [
            "ルール適用済み", "규칙 적용됨", "Reglas aplicadas", "Règles appliquées", "Regeln aktiv", "Regras aplicadas", "Правила применены", "Regole applicate",
        ],
        "Sample": ["サンプル", "샘플", "Ejemplo", "Exemple", "Beispiel", "Exemplo", "Пример", "Esempio"],
        "Save": ["保存", "저장", "Guardar", "Enregistrer", "Speichern", "Salvar", "Сохранить", "Salva"],
        "Search installed apps": [
            "アプリを検索", "설치된 앱 검색", "Buscar apps", "Rechercher une app", "Installierte Apps suchen", "Buscar apps", "Поиск приложений", "Cerca app",
        ],
        "Session duration": ["接続時間", "세션 시간", "Duración", "Durée", "Dauer", "Duração", "Длительность", "Durata"],
        "Set as default": [
            "既定にする", "기본값으로 설정", "Usar por defecto", "Définir par défaut", "Als Standard", "Definir como padrão", "Сделать основным", "Usa come predefinito",
        ],
        "Settings": ["設定", "설정", "Ajustes", "Réglages", "Einstellungen", "Ajustes", "Настройки", "Impostazioni"],
        "Start proxy when app opens": [
            "起動時にプロキシを開始", "앱 실행 시 프록시 시작", "Activar al abrir la app", "Activer à l’ouverture", "Beim Öffnen starten", "Ativar ao abrir o app",
            "Включать при запуске", "Attiva all’apertura",
        ],
        "Starting…": ["起動中…", "시작 중…", "Iniciando…", "Démarrage…", "Startet…", "Iniciando…", "Запуск…", "Avvio…"],
        "Starts all enabled rules. Manual sessions stay on.": [
            "全有効ルールを開始。手動セッションは続行します。", "모든 활성 규칙을 시작하며 수동 세션은 유지됩니다.", "Activa todas las reglas habilitadas. Las sesiones manuales continúan.",
            "Active toutes les règles sélectionnées. Les sessions manuelles continuent.", "Startet alle aktiven Regeln. Manuelle Sitzungen laufen weiter.",
            "Inicia todas as regras ativas. Sessões manuais continuam.", "Запускает все включённые правила. Ручные сеансы продолжаются.",
            "Avvia tutte le regole attive. Le sessioni manuali continuano.",
        ],
        "Stop after last followed app exits": [
            "最後の対象アプリ終了時に停止", "마지막 연동 앱 종료 시 중지", "Parar al cerrar la última app vinculada", "Arrêter après la dernière app liée",
            "Nach der letzten verknüpften App stoppen", "Parar ao fechar o último app vinculado", "Остановить при закрытии последнего связанного приложения",
            "Ferma alla chiusura dell’ultima app collegata",
        ],
        "Stopping…": ["停止中…", "중지 중…", "Deteniendo…", "Arrêt…", "Stoppt…", "Parando…", "Остановка…", "Arresto…"],
        "Suggested apps": ["おすすめのアプリ", "추천 앱", "Sugeridas", "Apps suggérées", "Empfohlene Apps", "Sugeridos", "Рекомендуемые", "Suggerite"],
        "System proxies": [
            "システムプロキシ", "시스템 프록시", "Proxies del sistema", "Proxys système", "Systemproxies", "Proxies do sistema", "Системные прокси", "Proxy di sistema",
        ],
        "TCP forwarding": ["TCP転送", "TCP 전달", "Reenvío TCP", "Transfert TCP", "TCP-Weiterleitung", "Encaminhamento TCP", "Перенаправление TCP", "Inoltro TCP"],
        "TCP ports": ["TCPポート", "TCP 포트", "Puertos TCP", "Ports TCP", "TCP-Ports", "Portas TCP", "Порты TCP", "Porte TCP"],
        "Target IPs": ["宛先IP", "대상 IP", "IP de destino", "IP cibles", "Ziel-IPs", "IPs de destino", "Целевые IP", "IP di destinazione"],
        "Test": ["テスト", "테스트", "Probar", "Tester", "Testen", "Testar", "Тест", "Prova"],
        "Test all": ["すべてテスト", "모두 테스트", "Probar todos", "Tout tester", "Alle testen", "Testar todos", "Проверить все", "Prova tutti"],
        "Test connection": [
            "接続テスト", "연결 테스트", "Probar conexión", "Tester la connexion", "Verbindung testen", "Testar conexão", "Проверить связь", "Prova connessione",
        ],
        "Timed out": ["時間切れ", "시간 초과", "Tiempo agotado", "Délai dépassé", "Zeitüberschreitung", "Tempo esgotado", "Тайм-аут", "Tempo scaduto"],
        "Timeout": ["タイムアウト", "시간 제한", "Espera máxima", "Délai maximal", "Zeitlimit", "Tempo limite", "Тайм-аут", "Tempo limite"],
        "Total TCP connections": [
            "累計 TCP 接続数", "누적 TCP 연결 수", "Total de conexiones TCP", "Total des connexions TCP", "TCP-Verbindungen gesamt", "Total de conexões TCP",
            "Всего TCP-подключений", "Connessioni TCP totali",
        ],
        "Unavailable or already added.": [
            "利用不可または追加済みです。", "사용할 수 없거나 이미 추가되었습니다.", "No disponible o ya añadida.", "Indisponible ou déjà ajoutée.",
            "Nicht verfügbar oder schon hinzugefügt.", "Indisponível ou já adicionado.", "Недоступно или уже добавлено.", "Non disponibile o già aggiunta.",
        ],
        "Unchanged": ["変更なし", "변경 없음", "Sin cambios", "Inchangé", "Unverändert", "Sem alteração", "Без изменений", "Invariata"],
        "Unexpected forwarding detected. Stopping.": [
            "想定外の転送を検出。停止中です。", "예상 밖의 전달을 감지하여 중지합니다.", "Reenvío inesperado. Deteniendo.", "Transfert inattendu. Arrêt en cours.",
            "Unerwartete Weiterleitung. Wird gestoppt.", "Encaminhamento inesperado. Parando.", "Неожиданное перенаправление. Остановка.",
            "Inoltro imprevisto. Arresto.",
        ],
        "Unreachable": ["接続不可", "연결 불가", "Inaccesible", "Inaccessible", "Unerreichbar", "Inacessível", "Недоступно", "Irraggiungibile"],
        "Use TCP ports, ranges or * (e.g. 80,443,8000-8010).": [
            "TCPポート、範囲または * を指定してください（80,443,8000-8010）。", "TCP 포트, 범위 또는 *를 입력하세요(예: 80,443,8000-8010).", "Usa puertos TCP, rangos o * (80,443,8000-8010).",
            "Utilisez des ports TCP, plages ou * (80,443,8000-8010).", "TCP-Ports, Bereiche oder * angeben (80,443,8000-8010).",
            "Use portas TCP, intervalos ou * (80,443,8000-8010).", "Введите TCP-порты, диапазоны или * (80,443,8000-8010).",
            "Usa porte TCP, intervalli o * (80,443,8000-8010).",
        ],
        "Used by ": ["使用中のアプリ · ", "사용 앱 · ", "En uso · ", "Utilisé par · ", "Genutzt von · ", "Em uso · ", "Используют · ", "In uso · "],
        "Username": ["ユーザー名", "사용자 이름", "Usuario", "Identifiant", "Benutzername", "Usuário", "Пользователь", "Utente"],
        "Verified": ["検証済み", "확인됨", "Verificado", "Vérifié", "Verifiziert", "Verificado", "Проверено", "Verificato"],
    ]
}
