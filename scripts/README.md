# Course Processing Scripts Usage

## Использование

### Базовый запуск

Обработка курсов в указанной папке:

```bash
# Из корня репозитория
node scripts/process-courses.js /path/to/courses

# Windows (полный путь)
node scripts/process-courses.js "E:\Downloads\Courses"

# Linux/Mac (полный путь)
node scripts/process-courses.js "/home/user/courses"

# Относительный путь
node scripts/process-courses.js sample
node scripts/process-courses.js "./my-courses"
```

### Dry-run режим (тестирование без изменений)

```bash
node scripts/process-courses.js /path/to/courses --dry-run --verbose
```

### Verbose режим (подробный вывод)

```bash
node scripts/process-courses.js /path/to/courses --verbose
```

### Комбинированные флаги

```bash
# Dry-run + verbose
node scripts/process-courses.js /path/to/courses --dry-run --verbose
```

## Примеры

```bash
# Обработать sample папку
node scripts/process-courses.js sample

# Проверить что будет сделано (без изменений)
node scripts/process-courses.js "E:\Downloads\JavaScript Courses" --dry-run --verbose

# Обработать с подробным выводом
node scripts/process-courses.js "/mnt/data/courses" --verbose
```

## Что делает скрипт

1. Сканирует папку с курсами
2. Для каждого курса:
   - Создаёт .info.json для плейлиста
   - Объединяет видео из вложенных папок в .mkv с chapters
   - Создаёт .info.json для каждого видео
   - Извлекает обложки (webp)
   - Удаляет нумерацию из названий
   - Удаляет пустые вложенные папки
3. Пропускает уже обработанные курсы (идемпотентность)

## Флаги

- `--dry-run` - режим симуляции (не вносит изменения)
- `--verbose` - подробный вывод всех операций

## Требования

- ffmpeg и ffprobe должны быть установлены и доступны в PATH
- Node.js v14+
